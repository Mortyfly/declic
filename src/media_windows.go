package main

import (
	"bufio"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// ---------------------------------------------------------------------------
// Lecture en cours : GlobalSystemMediaTransportControlsSessionManager (WinRT).
// Lu ET piloté dans un petit processus à part (« Declic.exe --media-watch ») :
// si Windows ou un lecteur se comporte mal, seul ce processus tombe, jamais
// Declic. Il donne l'état une fois par seconde, exécute les commandes
// (lecture/pause, suivant, précédent) sur la session affichée, et s'arrête
// avec Declic.

var (
	shcore                              = syscall.NewLazyDLL("shcore.dll")
	pCreateStreamOverRandomAccessStream = shcore.NewProc("CreateStreamOverRandomAccessStream")
	iidIStream                          = parseGUID("{0000000C-0000-0000-C000-000000000046}")
)

type mediaWatcher struct {
	mu       sync.Mutex
	cmd      *exec.Cmd
	stdin    io.WriteCloser
	info     MediaInfo
	at       time.Time
	asked    time.Time
	failures int
	failedAt time.Time
	lastErr  string
	lastWhy  string
	starting bool
	restart  bool // arrêté exprès (MediaRepair) : pas un échec
	noArt    bool // la lecture de la pochette a fait tomber le processus : on s'en passe
	artTry   bool
	seq      int
	acks     map[int]chan bool
}

var mediaW mediaWatcher

func mediaArtPath() string { return filepath.Join(dataDir(), "media-art.bin") }

// MediaPlaying : seulement les lecteurs déclarés à Windows (les conditions
// « de la musique joue » ne doivent pas se déclencher sur un jeu qui fait du bruit).
func (p *winPlatform) MediaPlaying() (bool, error) {
	m, err := p.mediaNowSMTC()
	return m.Playing, err
}

// MediaNow : la lecture déclarée à Windows, complétée pour les lecteurs qui
// donnent peu (Cider sans barre de lecture) ou rien du tout (Nuvio…).
func (p *winPlatform) MediaNow() (MediaInfo, error) {
	m, err := p.mediaNowSMTC()
	if err != nil {
		// Service de lecture de Windows muet ou en panne : Cider répond en
		// direct, sinon le son suffit.
		c, cider := MediaInfo{}, false
		if m.Stuck {
			if c, cider = ciderNow(); cider && c.Playing {
				c.Stuck = true
				return c, nil
			}
		}
		if g, ok := p.mediaFromAudio(m.Skipped); ok {
			markGuessShown(true)
			if g.Stuck = m.Stuck; g.Playing || !cider {
				return g, nil
			}
		}
		if cider {
			c.Stuck = true
			return c, nil
		}
		return m, err
	}
	if m.DurationMs == 0 && strings.Contains(strings.ToLower(m.App), "cider") {
		if pos, dur, ok := ciderTimeline(m.Playing); ok {
			m.PositionMs, m.DurationMs = pos, dur
		}
	}
	// Rien ne joue côté Windows : un lecteur non déclaré qui fait du son passe
	// avant un lecteur déclaré en pause ; sans rien de déclaré, il reste
	// affiché un moment après sa pause.
	// Le lecteur non déclaré affiché le reste pendant sa pause (sinon le bouton
	// suivant partirait vers l'autre lecteur), jusqu'à ce qu'un lecteur déclaré
	// se remette à jouer.
	if !m.Playing {
		if g, ok := p.mediaFromAudio(m.Skipped); ok && (g.Playing || m.Title == "" || guessShownRecently()) {
			markGuessShown(true)
			return g, nil
		}
	} else {
		markGuessShown(false)
	}
	return m, nil
}

func (p *winPlatform) mediaNowSMTC() (MediaInfo, error) {
	w := &mediaW
	w.mu.Lock()
	defer w.mu.Unlock()
	w.asked = time.Now()
	if w.failures >= 3 {
		// Trois échecs de suite : on réessaie quand même toutes les minutes.
		if time.Since(w.failedAt) < time.Minute {
			return MediaInfo{}, errors.New(T("état de lecture illisible sur ce PC"))
		}
		w.failures = 2
	}
	if w.cmd == nil && !w.starting {
		w.starting = true
		go w.start()
	}
	if time.Since(w.at) > 4*time.Second {
		return MediaInfo{}, errors.New(T("état de lecture pas encore connu"))
	}
	if w.info.Error != "" {
		return w.info, errors.New(T("état de lecture illisible sur ce PC"))
	}
	m := w.info
	if m.Playing && m.DurationMs > 0 { // la position avance entre deux relevés
		m.PositionMs = min(m.DurationMs, m.PositionMs+time.Since(w.at).Milliseconds())
	}
	return m, nil
}

// MediaControl : la commande part sur la session que le widget affiche (celle
// qui joue), pas sur celle que Windows juge « courante ». Si le lecteur ne
// réagit pas, la même commande passe par Windows (WM_APPCOMMAND envoyé au
// shell : elle ne dépend pas de la fenêtre au premier plan, contrairement
// aux touches multimédia, que la fenêtre de Declic garde pour elle).
// false : rien n'a pu partir, l'appelant envoie la touche.
func (p *winPlatform) MediaControl(op string) bool {
	w := &mediaW
	before, _ := p.MediaNow() // démarre le processus au besoin
	if before.Stuck && before.App == "Cider" && ciderControl(op) {
		mediaLog(op, "télécommande de Cider")
		return true
	}
	if before.Guess {
		// Lecteur non déclaré à Windows : la touche Espace (lecture/pause des
		// lecteurs vidéo) part directement dans sa fenêtre, sans la montrer.
		switch op {
		case "playpause", "play", "pause":
			if guessKey(0x20) {
				mediaLog(op, "touche Espace envoyée au lecteur")
				return true
			}
		}
	}
	sent := time.Now()
	direct := w.send(op)
	if op == "playpause" && direct {
		// Le lecteur a dit oui : l'état doit changer dans la seconde.
		changed := false
		for time.Since(sent) < 1300*time.Millisecond {
			time.Sleep(60 * time.Millisecond)
			w.mu.Lock()
			fresh, now := w.at.After(sent), w.info.Playing
			w.mu.Unlock()
			if fresh && now != before.Playing {
				changed = true
				break
			}
		}
		if changed {
			mediaLog(op, "direct")
			return true
		}
		// Pause ou lecture explicite : sans effet si le lecteur a fini par obéir.
		cmd := appcmdPlay
		if before.Playing {
			cmd = appcmdPause
		}
		ok := appCommand(cmd)
		mediaLog(op, "direct sans effet, commande Windows explicite")
		return ok
	}
	if direct {
		mediaLog(op, "direct")
		return true
	}
	if cmd, ok := appCommands[op]; ok && appCommand(cmd) {
		mediaLog(op, "commande Windows")
		return true
	}
	mediaLog(op, "touche multimédia")
	return false
}

// Commandes d'application de Windows (WM_APPCOMMAND).
const (
	appcmdNext      = 11
	appcmdPrev      = 12
	appcmdStop      = 13
	appcmdPlayPause = 14
	appcmdPlay      = 46
	appcmdPause     = 47
)

var appCommands = map[string]int{"playpause": appcmdPlayPause, "next": appcmdNext, "prev": appcmdPrev, "stop": appcmdStop, "play": appcmdPlay, "pause": appcmdPause}

// appCommand remet une commande multimédia au shell de Windows, qui la
// transmet au lecteur actif quelle que soit la fenêtre au premier plan.
func appCommand(cmd int) bool {
	h, _, _ := pFindWindowW.Call(ptr(utf16p("Shell_TrayWnd")), 0)
	if h == 0 {
		return false
	}
	var res uintptr
	r, _, _ := pSendMessageTimeoutW.Call(h, 0x0319, h, uintptr(cmd)<<16, 2, 800, uintptr(unsafe.Pointer(&res))) // WM_APPCOMMAND, SMTO_ABORTIFHUNG
	return r != 0
}

// mediaLog note la voie prise par une commande, une fois par changement de voie.
var mediaLogLast sync.Map

func mediaLog(op, how string) {
	if v, _ := mediaLogLast.Load(op); v == how {
		return
	}
	mediaLogLast.Store(op, how)
	logf("lecture en cours : « %s » envoyé par : %s", op, how)
}

// send transmet la commande au processus de lecture et attend sa réponse.
func (w *mediaWatcher) send(op string) bool {
	deadline := time.Now().Add(1500 * time.Millisecond)
	for {
		w.mu.Lock()
		in := w.stdin
		if in != nil {
			w.seq++
			id := w.seq
			ch := make(chan bool, 1)
			if w.acks == nil {
				w.acks = map[int]chan bool{}
			}
			w.acks[id] = ch
			w.mu.Unlock()
			if _, err := io.WriteString(in, op+" "+strconv.Itoa(id)+"\n"); err != nil {
				return false
			}
			select {
			case ok := <-ch:
				return ok
			case <-time.After(3 * time.Second):
				w.mu.Lock()
				delete(w.acks, id)
				w.mu.Unlock()
				return false
			}
		}
		w.mu.Unlock()
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func (w *mediaWatcher) start() {
	exe, err := os.Executable()
	if err != nil {
		w.mu.Lock()
		w.starting, w.failures = false, 3
		w.mu.Unlock()
		return
	}
	w.mu.Lock()
	args := []string{"--media-watch"}
	if w.noArt {
		args = append(args, "--no-art")
	}
	w.mu.Unlock()
	cmd := exec.Command(exe, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	stdin, _ := cmd.StdinPipe() // fermé à la sortie de Declic : le processus s'arrête
	out, err := cmd.StdoutPipe()
	if err == nil {
		err = cmd.Start()
	}
	w.mu.Lock()
	w.starting = false
	if err != nil {
		w.failures++
		w.mu.Unlock()
		return
	}
	w.cmd, w.stdin, w.artTry = cmd, stdin, false
	w.mu.Unlock()
	// Plus personne ne regarde depuis une minute : on l'arrête.
	stop := make(chan struct{})
	go func() {
		for {
			select {
			case <-stop:
				return
			case <-time.After(15 * time.Second):
			}
			w.mu.Lock()
			idle := time.Since(w.asked) > time.Minute
			w.mu.Unlock()
			if idle {
				_ = stdin.Close()
				_ = cmd.Process.Kill()
				return
			}
		}
	}()
	sc := bufio.NewScanner(out)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	got := false
	for sc.Scan() {
		var line struct {
			MediaInfo
			Ack    int    `json:"ack"`
			OK     bool   `json:"ok"`
			Why    string `json:"why"`
			ArtTry bool   `json:"artTry"`
		}
		if json.Unmarshal(sc.Bytes(), &line) != nil {
			continue
		}
		w.mu.Lock()
		switch {
		case line.Ack > 0:
			if line.Why != "" && line.Why != w.lastWhy {
				w.lastWhy = line.Why
				logf("lecture en cours : commande refusée par Windows (%s)", line.Why)
			}
			if ch := w.acks[line.Ack]; ch != nil {
				ch <- line.OK
				delete(w.acks, line.Ack)
			}
		case line.ArtTry:
			w.artTry = true
		default:
			got = true
			m := line.MediaInfo
			w.info, w.at, w.failures, w.artTry = m, time.Now(), 0, false
			if m.Error != w.lastErr { // une erreur de Windows : notée une fois dans le journal
				if m.Error != "" {
					logf("lecture en cours : %s", m.Error)
				}
				w.lastErr = m.Error
			}
		}
		w.mu.Unlock()
	}
	close(stop)
	err = cmd.Wait()
	w.mu.Lock()
	w.cmd, w.stdin = nil, nil
	for id, ch := range w.acks {
		ch <- false
		delete(w.acks, id)
	}
	idle := time.Since(w.asked) > time.Minute || w.restart
	w.restart = false
	switch {
	case w.artTry && !w.noArt:
		// Tombé en lisant la pochette : relancé sans elle, sans compter d'échec.
		w.noArt, w.artTry = true, false
		logf("lecture en cours : pochette illisible sur ce PC, affichage sans pochette")
	case !idle && (err != nil || !got):
		w.failures++
		w.failedAt = time.Now()
		logf("lecture en cours : le processus de lecture s'est arrêté (%v), essai %d", err, w.failures)
		if w.failures >= 3 {
			logf("lecture en cours : nouvel essai dans une minute")
		}
	}
	w.mu.Unlock()
}

// mediaArt : la pochette déjà écrite (une lecture par morceau).
type mediaArt struct {
	key   string
	id    string
	tries int
}

// MediaWatch : « Declic.exe --media-watch » écrit l'état de lecture une fois
// par seconde (une ligne JSON), exécute les commandes reçues sur son entrée
// (« next 12 ») et s'arrête à la fermeture de cette entrée.
func MediaWatch(noArt bool) int {
	var mu sync.Mutex
	enc := json.NewEncoder(os.Stdout)
	emit := func(v any) bool {
		mu.Lock()
		defer mu.Unlock()
		return enc.Encode(v) == nil
	}
	cmds := make(chan [2]string, 16)
	go func() {
		sc := bufio.NewScanner(os.Stdin)
		for sc.Scan() {
			if f := strings.Fields(sc.Text()); len(f) == 2 {
				cmds <- [2]string{f[0], f[1]}
			}
		}
		os.Exit(0)
	}()
	art := &mediaArt{}
	if noArt {
		art = nil
	}
	ticks := 0
	// Un seul gestionnaire pour toute la vie du processus : en redemander un
	// chaque seconde finissait par étouffer le service de Windows (des
	// centaines de fils d'exécution ouverts, plus aucune réponse).
	runtime.LockOSThread()
	pCoInitializeEx.Call(0, 0)
	mediaKeep.on = true
	for {
		m, err := mediaInfoWinRT(art, func() { emit(map[string]bool{"artTry": true}) })
		if err != nil {
			m = MediaInfo{Error: err.Error(), Stuck: errors.Is(err, errAsyncTimeout)}
		}
		if !emit(m) {
			return 0
		}
		select {
		case c := <-cmds:
			ok, err := mediaControlWinRT(c[0])
			id, _ := strconv.Atoi(c[1])
			why := ""
			if err != nil {
				why = err.Error()
			}
			emit(map[string]any{"ack": id, "ok": ok, "why": why})
			time.Sleep(200 * time.Millisecond) // le lecteur change d'état, puis on relit
		case <-time.After(time.Second):
			ticks++
			if ticks%mediaWatchCheckEvery != 0 {
				break
			}
			// Le service de lecture de Windows garde un peu de mémoire à
			// chaque relevé, sans jamais la rendre (~6 Mo par heure). Au-delà
			// du plafond, le processus s'arrête proprement entre deux
			// commandes : Declic le relance aussitôt, à neuf.
			if committedMemory() > mediaWatchMaxMemory {
				return 0
			}
			trimWorkingSet()
		}
	}
}

const (
	mediaWatchCheckEvery = 300      // relevés (~5 minutes)
	mediaWatchMaxMemory  = 80 << 20 // au démarrage : ~55 Mo
)

// mediaKeep (processus de lecture seulement) : le gestionnaire gardé d'un relevé
// à l'autre, ou la demande restée sans réponse. Tant qu'elle attend, aucune
// autre ne part : chaque demande bloque un fil de plus chez Windows.
var mediaKeep struct {
	on    bool
	mgr   uintptr
	op    uintptr
	since time.Time
}

const mediaAskAgain = 2 * time.Minute

func dropMediaManager() {
	if mediaKeep.on && mediaKeep.mgr != 0 {
		comRelease(mediaKeep.mgr)
		mediaKeep.mgr = 0
	}
}

func mediaManager() (uintptr, error) {
	k := &mediaKeep
	if k.mgr != 0 {
		return k.mgr, nil
	}
	op := k.op
	if op != 0 {
		if err := asyncState(op); err != nil {
			if errors.Is(err, errAsyncTimeout) && time.Since(k.since) < mediaAskAgain {
				return 0, err
			}
			comRelease(op)
			k.op, op = 0, 0
		}
	}
	if op == 0 {
		var err error
		if op, err = requestMediaManager(); err != nil {
			return 0, err
		}
		if err = awaitAsync(op); err != nil {
			if k.on && errors.Is(err, errAsyncTimeout) {
				k.op, k.since = op, time.Now()
			} else {
				comRelease(op)
			}
			return 0, err
		}
	}
	k.op = 0
	defer comRelease(op)
	var mgr uintptr
	if r, _, _ := syscall.SyscallN(vtbl(op, 8), op, uintptr(unsafe.Pointer(&mgr))); r != 0 || mgr == 0 { // GetResults
		return 0, errors.New("GetResults")
	}
	if k.on {
		k.mgr = mgr
	}
	return mgr, nil
}

func requestMediaManager() (uintptr, error) {
	if pRoGetActivationFactory.Find() != nil {
		return 0, errors.New("WinRT absent")
	}
	u := syscall.StringToUTF16("Windows.Media.Control.GlobalSystemMediaTransportControlsSessionManager")
	var hs uintptr
	if r, _, _ := syscall.SyscallN(pWindowsCreateString.Addr(), uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(&hs))); r != 0 {
		return 0, errors.New("HSTRING")
	}
	defer pWindowsDeleteString.Call(hs)
	var statics uintptr
	if r, _, _ := syscall.SyscallN(pRoGetActivationFactory.Addr(), hs, uintptr(unsafe.Pointer(&iidMediaManagerStatics)), uintptr(unsafe.Pointer(&statics))); r != 0 || statics == 0 {
		return 0, fmt.Errorf("fabrique 0x%X", uint32(r))
	}
	defer comRelease(statics)
	var op uintptr
	if r, _, _ := syscall.SyscallN(vtbl(statics, 6), statics, uintptr(unsafe.Pointer(&op))); r != 0 || op == 0 { // RequestAsync
		return 0, fmt.Errorf("RequestAsync 0x%X", uint32(r))
	}
	return op, nil
}

// withMediaSession ouvre le gestionnaire de Windows et choisit la session :
// celle qui joue vraiment passe avant celle que Windows considère comme
// « courante » (souvent un lecteur en pause pendant qu'une vidéo joue
// ailleurs). f n'est pas appelée si rien n'est ouvert.
func withMediaSession(f func(sess uintptr, status int32) error) error {
	return onCOMThread(func() error {
		mgr, err := mediaManager()
		if err != nil {
			return err
		}
		if !mediaKeep.on {
			defer comRelease(mgr)
		}
		var cur uintptr
		if r, _, _ := syscall.SyscallN(vtbl(mgr, 6), mgr, uintptr(unsafe.Pointer(&cur))); int32(r) < 0 { // GetCurrentSession
			dropMediaManager() // service arrêté ou relancé : on en redemande un
			return fmt.Errorf("GetCurrentSession 0x%X", uint32(r))
		}
		if cur != 0 {
			defer comRelease(cur)
		}
		status := func(sess uintptr) int32 {
			var pb uintptr
			if r, _, _ := syscall.SyscallN(vtbl(sess, 9), sess, uintptr(unsafe.Pointer(&pb))); r != 0 || pb == 0 { // GetPlaybackInfo
				return -1
			}
			defer comRelease(pb)
			var st int32 = -1
			syscall.SyscallN(vtbl(pb, 7), pb, uintptr(unsafe.Pointer(&st))) // get_PlaybackStatus
			return st
		}
		// La session courante si elle joue, sinon une autre qui joue, sinon la
		// première ouverte. Les vidéos des réseaux sociaux ne comptent pas.
		mediaSkipped = false
		best, bestStatus := uintptr(0), int32(-1)
		try := func(sess uintptr) (kept bool) {
			st := status(sess)
			if st < 0 && sess != cur || best != 0 && st != 4 {
				return false
			}
			if socialSession(sess, st) {
				mediaSkipped = mediaSkipped || st == 4
				return false
			}
			if best != 0 && best != cur {
				comRelease(best)
			}
			best, bestStatus = sess, st
			return true
		}
		if cur != 0 {
			try(cur)
		}
		if bestStatus != 4 {
			var list uintptr
			if r, _, _ := syscall.SyscallN(vtbl(mgr, 7), mgr, uintptr(unsafe.Pointer(&list))); r == 0 && list != 0 { // GetSessions
				defer comRelease(list)
				var n uint32
				syscall.SyscallN(vtbl(list, 7), list, uintptr(unsafe.Pointer(&n))) // get_Size
				for i := uint32(0); i < n && i < 32 && bestStatus != 4; i++ {
					var sess uintptr
					if r, _, _ := syscall.SyscallN(vtbl(list, 6), list, uintptr(i), uintptr(unsafe.Pointer(&sess))); r != 0 || sess == 0 { // GetAt
						continue
					}
					if !try(sess) {
						comRelease(sess)
					}
				}
			}
		}
		if best == 0 {
			return nil // rien d'ouvert
		}
		if best != cur {
			defer comRelease(best)
		}
		return f(best, bestStatus)
	})
}

// mediaSkipped : une vidéo d'un réseau social jouait au dernier choix.
var mediaSkipped bool

// socialSeen : le dernier avis rendu sur une session de navigateur. Relire le
// titre a un coût chez Windows : il ne l'est que si la vidéo a changé, ou
// toutes les trois secondes.
var socialSeen struct {
	key    string
	at     time.Time
	social bool
}

var socials socialMemory

// browserTabs : l'onglet affiché dans chaque fenêtre de navigateur.
func browserTabs() (out []string) {
	for _, w := range (&winPlatform{}).Windows() {
		if isBrowserApp(w.Process) {
			out = append(out, tabTitle(strings.TrimSpace(w.Title)))
		}
	}
	return out
}

func socialSession(sess uintptr, st int32) bool {
	var h uintptr
	if r, _, _ := syscall.SyscallN(vtbl(sess, 6), sess, uintptr(unsafe.Pointer(&h))); r != 0 { // SourceAppUserModelId
		return false
	}
	app := hstring(h)
	if !isBrowserApp(app) {
		return false
	}
	var end int64
	var tl uintptr
	if r, _, _ := syscall.SyscallN(vtbl(sess, 8), sess, uintptr(unsafe.Pointer(&tl))); r == 0 && tl != 0 { // GetTimelineProperties
		syscall.SyscallN(vtbl(tl, 7), tl, uintptr(unsafe.Pointer(&end)))
		comRelease(tl)
	}
	key := app + "|" + strconv.FormatInt(end, 10) + "|" + strconv.Itoa(int(st))
	if key == socialSeen.key && time.Since(socialSeen.at) < 3*time.Second {
		return socialSeen.social
	}
	var pop, props uintptr
	if r, _, _ := syscall.SyscallN(vtbl(sess, 7), sess, uintptr(unsafe.Pointer(&pop))); r != 0 || pop == 0 { // TryGetMediaPropertiesAsync
		return false
	}
	defer comRelease(pop)
	if awaitAsync(pop) != nil {
		return false
	}
	if r, _, _ := syscall.SyscallN(vtbl(pop, 8), pop, uintptr(unsafe.Pointer(&props))); r != 0 || props == 0 {
		return false
	}
	defer comRelease(props)
	var t, a uintptr
	title, artist := "", ""
	if r, _, _ := syscall.SyscallN(vtbl(props, 6), props, uintptr(unsafe.Pointer(&t))); r == 0 {
		title = hstring(t)
	}
	if r, _, _ := syscall.SyscallN(vtbl(props, 9), props, uintptr(unsafe.Pointer(&a))); r == 0 {
		artist = hstring(a)
	}
	next := false
	var pb, ctl uintptr
	if r, _, _ := syscall.SyscallN(vtbl(sess, 9), sess, uintptr(unsafe.Pointer(&pb))); r == 0 && pb != 0 { // GetPlaybackInfo
		if r, _, _ := syscall.SyscallN(vtbl(pb, 6), pb, uintptr(unsafe.Pointer(&ctl))); r == 0 && ctl != 0 { // Controls
			var v uint32
			syscall.SyscallN(vtbl(ctl, 12), ctl, uintptr(unsafe.Pointer(&v))) // IsNextEnabled
			next = v&0xFF != 0
			comRelease(ctl)
		}
		comRelease(pb)
	}
	socialSeen.key, socialSeen.at = key, time.Now()
	socialSeen.social = socials.judge(app, title, artist, st == 4, next, browserTabs, time.Now())
	return socialSeen.social
}

// asyncBool lance une opération « Try…Async » (méthode n° i) et lit son résultat.
func asyncBool(obj uintptr, i int, args ...uintptr) bool {
	var op uintptr
	if r, _, _ := syscall.SyscallN(vtbl(obj, i), append(append([]uintptr{obj}, args...), uintptr(unsafe.Pointer(&op)))...); r != 0 || op == 0 {
		return false
	}
	defer comRelease(op)
	if awaitAsync(op) != nil {
		return false
	}
	var ok uint32
	if r, _, _ := syscall.SyscallN(vtbl(op, 8), op, uintptr(unsafe.Pointer(&ok))); r != 0 { // GetResults
		return false
	}
	return ok&0xFF != 0
}

// mediaControlWinRT : lecture/pause, suivant, précédent… sur la session choisie.
func mediaControlWinRT(op string) (bool, error) {
	done := false
	op, arg, _ := strings.Cut(op, ":") // « seek:61000 », « shuffle:1 », « repeat:all »
	err := withMediaSession(func(sess uintptr, status int32) error {
		switch op {
		case "seek": // TryChangePlaybackPositionAsync, en centaines de ns
			ms, err := strconv.ParseInt(arg, 10, 64)
			done = err == nil && asyncBool(sess, 24, uintptr(ms*10000))
		case "shuffle": // TryChangeShuffleActiveAsync
			done = asyncBool(sess, 23, map[string]uintptr{"1": 1}[arg])
		case "repeat": // TryChangeAutoRepeatModeAsync : aucun, morceau, liste
			done = asyncBool(sess, 21, map[string]uintptr{"one": 1, "all": 2}[arg])
		case "playpause":
			// Pause ou lecture explicite selon l'état (sans risque de double
			// bascule), puis la bascule si le lecteur refuse.
			if status == 4 {
				done = asyncBool(sess, 11) // TryPauseAsync
			} else {
				done = asyncBool(sess, 10) // TryPlayAsync
			}
			if !done {
				done = asyncBool(sess, 20) // TryTogglePlayPauseAsync
			}
		case "play":
			done = asyncBool(sess, 10)
		case "pause":
			done = asyncBool(sess, 11)
		case "stop":
			done = asyncBool(sess, 12) // TryStopAsync
		case "next":
			done = asyncBool(sess, 16) // TrySkipNextAsync
		case "prev":
			done = asyncBool(sess, 17) // TrySkipPreviousAsync
		}
		return nil
	})
	return done, err
}

func mediaInfoWinRT(art *mediaArt, artTry func()) (MediaInfo, error) {
	var m MediaInfo
	err := withMediaSession(func(sess uintptr, status int32) error {
		m.Playing = status == 4
		m.Status = int(status)
		var app uintptr
		if r, _, _ := syscall.SyscallN(vtbl(sess, 6), sess, uintptr(unsafe.Pointer(&app))); r == 0 { // SourceAppUserModelId
			m.App = hstring(app)
		}
		mediaModes(sess, &m)
		// Position et durée (quand le lecteur les donne).
		var tl uintptr
		if r, _, _ := syscall.SyscallN(vtbl(sess, 8), sess, uintptr(unsafe.Pointer(&tl))); r == 0 && tl != 0 { // GetTimelineProperties
			var start, end, pos, upd int64
			syscall.SyscallN(vtbl(tl, 6), tl, uintptr(unsafe.Pointer(&start)))
			syscall.SyscallN(vtbl(tl, 7), tl, uintptr(unsafe.Pointer(&end)))
			syscall.SyscallN(vtbl(tl, 10), tl, uintptr(unsafe.Pointer(&pos)))
			syscall.SyscallN(vtbl(tl, 11), tl, uintptr(unsafe.Pointer(&upd)))
			if end <= start { // certains lecteurs ne donnent que la plage de recherche
				var maxSeek int64
				syscall.SyscallN(vtbl(tl, 9), tl, uintptr(unsafe.Pointer(&maxSeek))) // MaxSeekTime
				if maxSeek > start {
					end = maxSeek
				}
			}
			comRelease(tl)
			if dur := (end - start) / 10000; dur > 0 && dur < 48*3600*1000 {
				p := (pos - start) / 10000
				if m.Playing && upd > 0 { // temps écoulé depuis le dernier relevé du lecteur
					nowFT := time.Now().UnixNano()/100 + 116444736000000000
					if d := (nowFT - upd) / 10000; d > 0 && d < dur {
						p += d
					}
				}
				m.DurationMs, m.PositionMs = dur, max(0, min(p, dur))
			}
		}
		var pop uintptr
		if r, _, _ := syscall.SyscallN(vtbl(sess, 7), sess, uintptr(unsafe.Pointer(&pop))); r == 0 && pop != 0 { // TryGetMediaPropertiesAsync
			defer comRelease(pop)
			if awaitAsync(pop) == nil {
				var props uintptr
				if r, _, _ := syscall.SyscallN(vtbl(pop, 8), pop, uintptr(unsafe.Pointer(&props))); r == 0 && props != 0 {
					defer comRelease(props)
					var t, a, al uintptr
					if r, _, _ := syscall.SyscallN(vtbl(props, 6), props, uintptr(unsafe.Pointer(&t))); r == 0 { // Title
						m.Title = hstring(t)
					}
					if r, _, _ := syscall.SyscallN(vtbl(props, 9), props, uintptr(unsafe.Pointer(&a))); r == 0 { // Artist
						m.Artist = hstring(a)
					}
					if r, _, _ := syscall.SyscallN(vtbl(props, 10), props, uintptr(unsafe.Pointer(&al))); r == 0 { // AlbumTitle
						m.Album = hstring(al)
					}
					if art != nil && m.Title != "" {
						key := m.App + "|" + m.Title + "|" + m.Artist
						if key != art.key || (art.id == "" && art.tries < 3) {
							if key != art.key {
								art.key, art.id, art.tries = key, "", 0
							}
							art.tries++
							artTry() // si la lecture de la pochette fait tomber le processus, Declic s'en passera
							if data := mediaThumbnail(props); len(data) > 0 {
								tmp := mediaArtPath() + ".tmp"
								if os.WriteFile(tmp, data, 0o600) == nil && os.Rename(tmp, mediaArtPath()) == nil {
									h := sha1.Sum(append([]byte(key), data[:min(len(data), 512)]...))
									art.id = hex.EncodeToString(h[:6])
								}
							}
						}
						m.Art = art.id
					}
				}
			}
		}
		return nil
	})
	m.Skipped = mediaSkipped
	socials.kept(m, time.Now())
	return m, err
}

// mediaModes : ce que le lecteur accepte (avancer dans le morceau, lecture
// aléatoire, répétition) et où il en est.
func mediaModes(sess uintptr, m *MediaInfo) {
	var pb uintptr
	if r, _, _ := syscall.SyscallN(vtbl(sess, 9), sess, uintptr(unsafe.Pointer(&pb))); r != 0 || pb == 0 { // GetPlaybackInfo
		return
	}
	defer comRelease(pb)
	var ctl uintptr
	if r, _, _ := syscall.SyscallN(vtbl(pb, 6), pb, uintptr(unsafe.Pointer(&ctl))); r == 0 && ctl != 0 { // Controls
		defer comRelease(ctl)
		on := func(i int) bool {
			var v uint32
			r, _, _ := syscall.SyscallN(vtbl(ctl, i), ctl, uintptr(unsafe.Pointer(&v)))
			return r == 0 && v&0xFF != 0
		}
		m.CanShuffle, m.CanRepeat, m.Seek = on(17), on(18), on(20)
	}
	ref := func(i int) (uint32, bool) { // IReference<T> : peut manquer
		var p uintptr
		if r, _, _ := syscall.SyscallN(vtbl(pb, i), pb, uintptr(unsafe.Pointer(&p))); r != 0 || p == 0 {
			return 0, false
		}
		defer comRelease(p)
		var v uint32
		r, _, _ := syscall.SyscallN(vtbl(p, 6), p, uintptr(unsafe.Pointer(&v)))
		return v, r == 0
	}
	if v, ok := ref(9); ok && v < 3 {
		m.Repeat = []string{"off", "one", "all"}[v]
	}
	if v, ok := ref(11); ok {
		m.Shuffle = v&0xFF != 0
	}
}

// mediaThumbnail : la pochette du morceau (PNG ou JPEG), 3 Mo au plus.
func mediaThumbnail(props uintptr) []byte {
	if pCreateStreamOverRandomAccessStream.Find() != nil {
		return nil
	}
	var ref uintptr
	if r, _, _ := syscall.SyscallN(vtbl(props, 15), props, uintptr(unsafe.Pointer(&ref))); r != 0 || ref == 0 { // get_Thumbnail (SDK : Title 6 … Genres 12, AlbumTrackCount 13, PlaybackType 14, Thumbnail 15)
		return nil
	}
	defer comRelease(ref)
	var op uintptr
	if r, _, _ := syscall.SyscallN(vtbl(ref, 6), ref, uintptr(unsafe.Pointer(&op))); r != 0 || op == 0 { // OpenReadAsync
		return nil
	}
	defer comRelease(op)
	if awaitAsync(op) != nil {
		return nil
	}
	var ras uintptr
	if r, _, _ := syscall.SyscallN(vtbl(op, 8), op, uintptr(unsafe.Pointer(&ras))); r != 0 || ras == 0 { // GetResults
		return nil
	}
	defer comRelease(ras)
	var ist uintptr
	if r, _, _ := pCreateStreamOverRandomAccessStream.Call(ras, uintptr(unsafe.Pointer(&iidIStream)), uintptr(unsafe.Pointer(&ist))); r != 0 || ist == 0 {
		return nil
	}
	defer comRelease(ist)
	var out []byte
	buf := make([]byte, 64<<10)
	for len(out) < 3<<20 {
		var n uint32
		r, _, _ := syscall.SyscallN(vtbl(ist, 3), ist, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), uintptr(unsafe.Pointer(&n))) // ISequentialStream::Read
		if n > 0 {
			out = append(out, buf[:n]...)
		}
		if (r != 0 && r != 1) || n == 0 {
			break
		}
	}
	return out
}

func mediaPlayingWinRT() (bool, error) {
	m, err := mediaInfoWinRT(nil, nil)
	return m.Playing, err
}
