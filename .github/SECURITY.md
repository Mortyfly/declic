# Security policy

Declic is a free, personal project in beta, maintained by one person.

## Reporting a vulnerability

Please do **not** report security issues in public Issues or in the forum.

Use GitHub's private reporting instead: **Security › Report a vulnerability**
on [Mortyfly/declic](https://github.com/Mortyfly/declic/security/advisories/new).

Useful details: the Declic version (About), what an attacker could do, and the
steps to reproduce. A first answer usually comes within a few days.

## Supported versions

Only the latest release, from
[Mortyfly/declic-versions](https://github.com/Mortyfly/declic-versions/releases/latest),
receives fixes. Declic checks for updates on its own and installs them in one
click.

## Sharing shortcuts and connections

Shortcuts (`.declic`) and connections (`.declicplugin`) shared by other people
are plain text. Before installing one, open it to see what it does: Declic
lists the sensitive steps of a shortcut before importing it, keeps its
automations paused, and a connection can only contact the address set in its
settings.
