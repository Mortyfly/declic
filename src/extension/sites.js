// Les sites connus. Rien n'est lu tant qu'un site n'est pas autorisé dans la
// fenêtre de l'extension : le navigateur lui-même bloque l'accès.
var SITES = [
  { id: "youtube", name: "YouTube", matches: ["https://www.youtube.com/*", "https://music.youtube.com/*"] },
  { id: "spotify", name: "Spotify", matches: ["https://open.spotify.com/*"] },
  { id: "deezer", name: "Deezer", matches: ["https://www.deezer.com/*"] },
  { id: "flavibot", name: "FlaviBot (Discord)", matches: ["https://flavibot.xyz/*"] },
];
