TradeCraft server
=================

This archive holds tradecraft-server, which serves TradeCraft's charts and tools to browsers, its licences
(LICENSE-MIT, LICENSE-APACHE, NOTICE, THIRD_PARTY_NOTICES.txt) and, in the Linux archives,
tradecraft-server.service, a systemd unit. Downloads, Docker and the desktop app:
https://srivathsanvenkateswaran.github.io/TradeCraft/

Start it
--------

    ./tradecraft-server

and open http://localhost:3777/app on the same computer; / goes there too. The classic version, deprecated,
is at /classic for this release. It keeps its data in
the user's TradeCraft folder (~/.config/TradeCraft on Linux); TRADECRAFT_ROOT=/some/folder puts it there.
PORT=4000 or -port 4000 picks another port.

Other machines
--------------

    ./tradecraft-server -host 0.0.0.0

answers every machine on your network. Each browser there pairs once: open http://<this computer's
address>:3777/pair and type the pairing code the server printed. A code pairs one browser and lasts 15
minutes; a new one is printed when it is needed. TradeCraft speaks plain HTTP, so use it on a network you
trust or behind a reverse proxy that does TLS. -host 0.0.0.0 answers on every interface: on a server with
a public address that is the whole internet, so put a firewall or a VPN in front of it there. A name other than this computer's addresses, such as
pi.local, has to be listed: -host-name pi.local (or TC_HOST_NAME=pi.local).

Only this computer may enter data keys, change custom indicators, pair and revoke browsers and stop the
server. A browser on this computer that opens http://localhost:3777/app is this computer's. One that can't
(a remote desktop, a container) can pair with the host code instead: start the server with -host-pairing
(TC_HOST_PAIRING=1) and it prints the host code under the pairing code. The browser that types it on
/pair is paired as this computer's own. A host code pairs one browser and lasts 15 minutes; for a new one,
run this on this computer:

    ./tradecraft-server pairing host-code

./tradecraft-server pairing lists the paired browsers, and ./tradecraft-server pairing revoke <id> unpairs
one, host browsers too.

Data keys
---------

    ./tradecraft-server keys set finnhub

asks for the key without showing it. keys list, keys remove and keys test do the rest. Where the system
has no credential store, keys are kept in the data folder's secrets.json, readable by its owner only.
TC_KEY_<SOURCE>_<FIELD> variables set a key too and win over a stored one.

As a service on Linux
---------------------

The unit runs the server as the user tradecraft, keeps the data in /var/lib/tradecraft, answers every
interface and prints a host code. As root:

    sudo useradd --system --home-dir /var/lib/tradecraft --shell /usr/sbin/nologin tradecraft
    sudo install -m 755 tradecraft-server /usr/local/bin/
    sudo cp tradecraft-server.service /etc/systemd/system/
    sudo systemctl enable --now tradecraft-server
    sudo journalctl -u tradecraft-server

The last shows the pairing code and the host code. Members of the adm and systemd-journal groups can read
the journal too (on a Raspberry Pi the first user is in adm), and whoever has the host code can make their
browser the host: keep those groups to people you trust. Keys for the service:

    sudo -u tradecraft env TRADECRAFT_ROOT=/var/lib/tradecraft /usr/local/bin/tradecraft-server keys set finnhub

and a new host code:

    sudo -u tradecraft env TRADECRAFT_ROOT=/var/lib/tradecraft /usr/local/bin/tradecraft-server pairing host-code

To upgrade, put the new tradecraft-server in place and restart the service; the data stays:

    sudo install -m 755 tradecraft-server /usr/local/bin/
    sudo systemctl restart tradecraft-server

Back up /var/lib/tradecraft while the service is stopped. It holds data/secrets.json, your keys, so keep
the backup as private as the folder.
