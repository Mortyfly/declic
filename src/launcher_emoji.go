package main

import "strings"

// Emojis du mini-lanceur : « emoji cœur » ou « :cœur », collé dans l'appli.

var emojiPrefixes = []string{"emoji ", "émoji ", "smiley ", ":"}

func emojiQuery(q string) (string, bool) {
	low := strings.ToLower(q)
	for _, p := range emojiPrefixes {
		if strings.HasPrefix(low, p) {
			return strings.TrimSpace(q[len(p):]), true
		}
	}
	return "", false
}

func searchEmojis(q string) []*LItem {
	want, ok := emojiQuery(q)
	if !ok {
		return nil
	}
	words := strings.Fields(fold(want))
	var out []*LItem
	for _, line := range strings.Split(emojiTable, "\n") {
		sym, keys, ok := strings.Cut(strings.TrimSpace(line), " ")
		if !ok {
			continue
		}
		hit := true
		for _, w := range words {
			hit = hit && wordPrefix(fold(keys), w)
		}
		if !hit {
			continue
		}
		fr, en, _ := strings.Cut(keys, " | ")
		label := fr
		if currentLang() != "fr" {
			label = en
		}
		out = append(out, &LItem{ID: "emoji:" + sym, Kind: "emoji", Title: sym + "  " + label, Sub: "Emoji", Glyph: "chat", target: sym,
			score:   120 - float64(len(out))/10,
			Actions: []LAction{{ID: "paste", Label: T("Coller dans l'appli"), Glyph: "paste", Keys: "Entrée"}, {ID: "copy", Label: T("Copier"), Glyph: "copy", Keys: "Ctrl+C"}}})
		if len(out) >= 18 {
			break
		}
	}
	return out
}

const emojiTable = `😀 sourire content | smile happy grin
😂 rire larmes mdr | joy laugh tears lol
🤣 rire par terre ptdr | rofl laugh
😊 sourire rougir | blush smile
😉 clin d'œil | wink
😍 amoureux yeux cœur | love heart eyes
😘 bisou | kiss
😎 lunettes cool | cool sunglasses
🤔 réflexion pensif hmm | thinking
😅 gêné sueur | sweat smile
🙃 à l'envers ironie | upside down
😐 neutre | neutral
🙄 yeux au ciel | eye roll
😴 dormir dodo | sleep
😢 triste larme | sad cry
😭 pleurer sanglots | sob cry
😡 colère fâché | angry mad
🤯 cerveau explosé | mind blown
😱 peur cri | scream fear
🥳 fête anniversaire | party birthday
🤗 câlin | hug
🤫 chut silence | shush quiet
🥺 supplier mignon | pleading
😇 ange | angel
🤡 clown | clown
💀 mort crâne | skull dead
👻 fantôme | ghost
🤖 robot | robot
👍 pouce ok bien | thumbs up yes
👎 pouce bas non | thumbs down no
👌 ok parfait | ok perfect
👏 bravo applaudir | clap applause
🙏 merci prière s'il te plaît | thanks please pray
🤝 poignée de main accord | handshake deal
👋 salut coucou | wave hello bye
✌️ paix victoire | peace victory
🤞 doigts croisés chance | fingers crossed luck
💪 muscle force | strong muscle
👀 yeux regarder | eyes look
🧠 cerveau | brain
❤️ cœur rouge amour | red heart love
🧡 cœur orange | orange heart
💛 cœur jaune | yellow heart
💚 cœur vert | green heart
💙 cœur bleu | blue heart
💜 cœur violet | purple heart
🖤 cœur noir | black heart
🤍 cœur blanc | white heart
💔 cœur brisé | broken heart
✨ étincelles brillant | sparkles
⭐ étoile | star
🔥 feu | fire hot
⚡ éclair foudre | lightning bolt
💥 explosion boum | boom explosion
🎉 fête confettis bravo | tada party celebrate
🎂 gâteau anniversaire | birthday cake
🎁 cadeau | gift present
🎄 sapin noël | christmas tree
🏆 trophée victoire | trophy win
🥇 médaille or premier | gold medal first
🎮 manette jeu | game controller
🎧 casque musique | headphones music
🎵 note musique | music note
🎬 film clap | movie clapper
📷 photo appareil | camera photo
🚀 fusée lancement | rocket launch
🚗 voiture | car
🚲 vélo | bike
✈️ avion voyage | plane travel
🏠 maison | house home
🏖️ plage vacances | beach holiday
🌍 terre monde | earth world
☀️ soleil beau | sun sunny
🌧️ pluie | rain
❄️ neige flocon froid | snow cold
🌈 arc-en-ciel | rainbow
🌙 lune nuit | moon night
🌸 fleur cerisier | flower blossom
🌹 rose fleur | rose flower
🍀 trèfle chance | clover luck
🐱 chat | cat
🐶 chien | dog
🦊 renard | fox
🐻 ours | bear
🐸 grenouille | frog
🦄 licorne | unicorn
🐝 abeille | bee
🍕 pizza | pizza
🍔 burger hamburger | burger
🍟 frites | fries
🍝 pâtes spaghetti | pasta spaghetti
🍎 pomme | apple
🥐 croissant | croissant
🍫 chocolat | chocolate
☕ café | coffee
🍺 bière | beer
🍷 vin | wine
🥂 santé trinquer | cheers toast
✅ validé fait coche | done check yes
❌ croix non erreur | cross no error
⚠️ attention danger | warning
❓ question | question
❗ exclamation important | exclamation important
➡️ flèche droite | arrow right
⬅️ flèche gauche | arrow left
⬆️ flèche haut | arrow up
⬇️ flèche bas | arrow down
🔴 rond rouge | red circle
🟢 rond vert | green circle
📌 épingle | pin
📎 trombone | paperclip
📅 calendrier date | calendar date
⏰ réveil heure | alarm clock
⏳ sablier attendre | hourglass wait
📧 mail e-mail | email
📞 téléphone appel | phone call
📱 téléphone portable | mobile phone
💻 ordinateur portable | laptop computer
🖥️ écran ordinateur | desktop computer
⌨️ clavier | keyboard
🖱️ souris | mouse
💡 idée ampoule | idea bulb
🔒 cadenas verrou | lock
🔑 clé | key
🔍 loupe recherche | search magnifier
🛠️ outils réparer | tools fix
📝 note écrire | memo note write
📚 livres étude | books study
💰 argent sac | money bag
💶 billet euro | euro money
🛒 courses chariot | shopping cart
🗑️ poubelle corbeille | trash bin
♻️ recycler | recycle
💯 cent parfait | hundred perfect
🇫🇷 drapeau france | france flag`
