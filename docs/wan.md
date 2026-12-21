# Étape 2 — Relier Windows 10 au VPS avec une mire

Le VPS héberge uniquement le serveur de test. L’agent Windows x64 se connecte au VPS directement en WebSocket sécurisé (WSS) sur TCP 443. Il utilise TailRTC pour envoyer une mire animée. Il ne capture aucun écran, n’exécute aucune commande et ne s’installe pas comme service. Le pilote accepte un seul poste et une seule réservation à la fois.

```text
Windows 10 x64                                      VPS Linux
WeRemote-Mire.exe ── WSS sortant, TLS 1.3 mutuel ──► 443 TCP ──► serveur
  ↕ UDP sur 127.0.0.1 uniquement                                   ↕
probe.exe (TailRTC)                                      relais TURN et console
                                                                  ↕
Poste administrateur ───────────── SSH ──────────────► 127.0.0.1:28787 et :23478
```

Le navigateur peut être sur le même poste que la mire. SSH ne transporte pas la connexion WSS de l’agent. Aucun domaine ou certificat public n’est requis. Le certificat auto-signé du serveur est fourni par SCP à l’agent, qui vérifie cette identité indépendamment de l’adresse IP. Le nom de vérification interne `hub.weremote.test` n’a besoin d’aucune entrée DNS. Le VPS reste un composant de confiance pour la signalisation et la distribution du code.

## 1. Préparer sur le VPS

Utiliser un VPS de test avec Docker Engine, BuildKit, Compose v2, Git, Python 3 et OpenSSL 3. Prévoir plusieurs minutes pour la première compilation. Les commandes supposent le dépôt dans `/srv/weremote`. Conserver Headscale actif pendant cette étape.

```bash
cd /srv/weremote
git pull --ff-only
./wan.sh prepare
docker ps --format '{{.Names}}  {{.Ports}}'
```

Le script fabrique l’image et `.wan/WeRemote-Mire.zip`. Conserver l’empreinte SHA-256 affichée pour la comparer sur Windows. Aucun port n’est publié par cette commande. La clé privée du serveur reste dans le dossier privé `.wan/hub/`. Ne jamais élargir les permissions du dossier parent `.wan/`.

## 2. Créer l’identité du poste

Sur Windows 10 x64, utiliser PowerShell avec le client OpenSSH. Remplacer `adresse-du-vps` par l’IP ou le nom du serveur. Vérifier la clé d’hôte SSH avec l’empreinte connue. Ne pas ignorer une alerte de changement de clé.

```powershell
$vps = "codex@adresse-du-vps"
$dir = Join-Path $env:LOCALAPPDATA ("WeRemote-Mire-" + [guid]::NewGuid())
New-Item -ItemType Directory -Path $dir | Out-Null
Set-Location $dir
scp -P 32133 "${vps}:/srv/weremote/.wan/WeRemote-Mire.zip" .
Get-FileHash .\WeRemote-Mire.zip -Algorithm SHA256
```

Comparer le résultat à l’empreinte affichée par le VPS. En cas de différence, arrêter le test. Le paquet de laboratoire n’est pas signé Authenticode. Conserver les protections Windows actives.

```powershell
Expand-Archive .\WeRemote-Mire.zip -DestinationPath .
.\WeRemote-Mire.exe init
scp -P 32133 .\identity.crt "${vps}:/srv/weremote/.wan/agent.crt"
```

Transférer uniquement le certificat public `identity.crt`. La clé privée `identity.key` reste dans ce dossier du profil Windows. Ne pas relancer `init` pour une simple reconnexion. Garder la fenêtre ouverte pour l’étape 4.

## 3. Activer le serveur

Ne publier que le port WSS de l’agent, idéalement limité à l’adresse de sortie du poste par le pare-feu de l’hébergeur durant le test. Vérifier les règles réseau de Docker et du VPS. Les ports 28787 et 23478 doivent rester locaux. Le lancement affiche un lien privé qui donne accès au test pendant la vie du serveur. Ne pas partager ce lien.

### Si TCP 443 est libre

```bash
cd /srv/weremote
./wan.sh start
./wan.sh status
```

### Si Headscale utilise déjà TCP 443

Deux possibilités sont prévues. Choisir une seule variante.

- Pour laisser Headscale en service, autoriser temporairement TCP 8443 et lancer `WEREMOTE_WAN_PORT=8443 ./wan.sh start`. À l’étape 4, utiliser `adresse-du-vps:8443`. Ce test ne vérifie pas l’accès au port 443.
- Pour tester exactement TCP 443, réserver une fenêtre d’interruption du pilote Headscale. Vérifier que la connexion SSH au VPS est indépendante de Headscale. Si d’autres utilisateurs dépendent de ce service, préférer le port alternatif. Une fois le paquet prêt et le certificat transféré, exécuter les commandes suivantes depuis le dépôt.

```bash
docker compose --env-file .env.pilot stop headscale &&
  (./wan.sh start || docker compose --env-file .env.pilot start headscale)
```

Le projet `weremote-wan` ne gère pas Headscale. Aucun volume du pilote n’est supprimé. Pour libérer le port et rétablir Headscale après l’essai, suivre l’étape 6. Ne pas arrêter un autre service si le port est occupé par une autre application.

## 4. Lancer l’agent au premier plan sur Windows

Dans la fenêtre de l’étape 2, saisir le nom ou l’adresse IP du VPS sans préfixe HTTPS. Aucun droit administrateur n’est requis.

```powershell
.\WeRemote-Mire.exe adresse-du-vps
```

Attendre **Agent de test connecté · WSS avec authentification mutuelle**. Si la connexion échoue, vérifier le port, le pare-feu, les horloges, la validité des certificats et l’origine du paquet. Un proxy qui refuse WebSocket ou intercepte TLS peut bloquer cette liaison. Ne pas désactiver la vérification TLS.

## 5. Vérifier dans Chrome ou Edge

Dans une seconde fenêtre sur le poste administrateur, conserver cette connexion SSH ouverte.

```powershell
ssh -N -o ExitOnForwardFailure=yes -p 32133 -L 28787:127.0.0.1:28787 -L 23478:127.0.0.1:23478 codex@adresse-du-vps
```

Ouvrir le lien privé complet de l’étape 3 sans modifier `127.0.0.1`. Utiliser `./wan.sh link` sur le VPS pour le retrouver. Cliquer sur **Lancer le test**. Attendre la mire, DTLS établi, H.265 ou H.264, deux canaux ouverts et la réponse au ping. Arrêter puis relancer pour confirmer que le poste se reconnecte. Chaque réservation dure au maximum 60 secondes.

L’agent s’arrête après 15 minutes. Pour tester une coupure, utiliser Ctrl+C dans sa fenêtre pendant la lecture. La console doit détecter l’arrêt. Relancer la commande de l’étape 4 pour reprendre les essais. L’agent ne s’enregistre pas au démarrage du PC.

Après validation de la première liaison, suivre les [essais de reconnexion et de changement de réseau](reseau.md).

## 6. Fermer le pilote

Arrêter l’agent et les redirections SSH avec Ctrl+C dans les deux fenêtres. Sur le VPS, exécuter les commandes suivantes.

```bash
cd /srv/weremote
./wan.sh stop
# Seulement si Headscale a été arrêté pour le test
docker compose --env-file .env.pilot start headscale
docker compose --env-file .env.pilot exec -T headscale headscale debug health
```

Retirer les ouvertures temporaires du pare-feu. Le certificat du poste est valable 7 jours et celui du serveur 30 jours. Pour changer de poste, refaire l’étape 2 dans un nouveau dossier et relancer `./wan.sh start` avec le nouveau certificat. Le serveur ne fait confiance qu’au dernier certificat chargé. Pour renouveler l’identité serveur, arrêter le pilote, déplacer `.wan` dans une archive privée hors dépôt puis refaire toutes les étapes.

## Reproduire les tests locaux de développement

Après préparation, extraire le paquet dans un répertoire privé de test et exécuter le client sous Wine 12 avec `init`. Copier son certificat public sur le serveur comme à l’étape 2. Démarrer avec `WEREMOTE_WAN_BIND=127.0.0.1 ./wan.sh start`, puis lancer le client avec l’adresse `127.0.0.1` sous Wine. Si Docker ne peut pas publier un port privilégié, définir aussi `WEREMOTE_WAN_PORT=8443` au lancement et adapter l’adresse du client.

Avec les [dépendances Python](../tests/requirements.txt) et Chromium sur ce même hôte, exécuter `CHECK_EXPIRY=1 python3 tests/wan.py`. Le test contrôle le contenu du ZIP, le refus d’un accès sans certificat, la vidéo, les canaux et l’expiration côté serveur. Wine 10 ne prend pas en charge l’option Winsock SIO_UDP_NETRESET utilisée par Go. Les essais sous Wine ne remplacent pas une validation Windows native sur deux réseaux.
