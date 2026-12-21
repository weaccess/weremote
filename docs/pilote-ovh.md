# Pilote Headscale sur OVH avec Windows 10 x64

Ce premier essai permet d'inscrire un poste de test, de vérifier son nom privé puis de préparer TailRemote en HTTPS. La console vidéo reste accessible par le tunnel SSH existant. La politique initiale interdit les communications entre postes. L'annuaire, la passerelle navigateur et le contrôle à distance depuis WeRemote restent à développer.

Le profil utilise **Headscale 0.30.0-alpha.1**. Réserver ce déploiement aux essais, sur un système maintenu. Ubuntu 25.04 est arrivé en fin de support en janvier 2026. Si le VPS est encore sur cette version, migrer vers une LTS prise en charge avant de l'exposer. Sauvegarder le volume Headscale à l'arrêt et la configuration avant tout changement. Utiliser une instance dédiée sans postes existants à migrer.

## 1. Choisir le point d'entrée

Sur le VPS, vérifier les ports et la version de Compose (2.24.4 minimum pour `!override`).

```bash
cat /etc/os-release
docker compose version
sudo ss -lntup | grep -E ':(443|3478)\b'
docker ps --format 'table {{.Names}}\t{{.Ports}}'
```

**Accès direct recommandé** si 443/TCP et 3478/UDP sont libres. Dans la zone DNS OVH de `weaccess.pro`, créer uniquement l'entrée **A** de sous-domaine **hs** vers l'IPv4 publique du VPS. Vérifier qu'aucun AAAA ou CNAME incompatible ne subsiste. Autoriser 443/TCP (coordination, DERP et validation TLS-ALPN-01 par Let's Encrypt) et 3478/UDP (STUN) sur le pare-feu fournisseur et l'hôte. Contrôler les publications Docker même avec UFW actif. Le TURN de la mire utilise déjà 3478 en **TCP** sur la boucle locale, ce qui est compatible. Aucun besoin d'ouvrir 80, 18085, 8787, 7443 ou 17581. Conserver l'accès SSH d'administration.

**Variante Traefik mutualisé** si les deux serveurs ont déjà un lien privé chiffré indépendant de Headscale. Faire pointer `hs` vers l'IPv4 publique de Traefik. Sur le VPS, dans `.env.pilot` créé à l'étape 2, remplacer `compose.direct.yaml` par `compose.traefik.yaml` et ajouter `WEREMOTE_TUNNEL_IPV4=10.77.0.2` avec la véritable IPv4 du VPS sur le tunnel. Autoriser 18085/TCP uniquement depuis docker1 sur ce lien. Ne jamais utiliser l'IP publique ou 0.0.0.0 ici.

Sur docker1, adapter [le fichier dynamique](../infrastructure/weremote.traefik.yml.example) avec cette même IP, puis le déposer sous `~/sogo/traefik-dynamic/weremote.yml`. Le modèle utilise `websecure`, `leresolver` et `crowdsec@file`. La règle existante sur `infosat-telecom.fr` et `www.infosat-telecom.fr` reste intacte. Vérifier que le conteneur Traefik atteint l'adresse du tunnel et que le proxy et ses middlewares acceptent les mises à niveau de protocole de Headscale et DERP, y compris les requêtes POST. Une réponse de santé seule ne suffit pas à le confirmer. Cette variante laisse STUN interne. Le relais DERP sur HTTPS peut alors être davantage sollicité. Un proxy UDP classique masquerait à STUN l'adresse source réelle du poste.

**Dans les deux cas**, réserver `ts.weaccess.pro` à MagicDNS. Ne créer ni wildcard ni entrée publique pour les postes. Les défis DNS-01 des postes utiliseront des TXT temporaires. Choisir des noms neutres, les noms certifiés peuvent apparaître dans les journaux publics de transparence.

## 2. Démarrer uniquement Headscale

Depuis le répertoire du projet sur le VPS, conserver le même nom de projet Docker et les éventuels réglages locaux. Le fichier `.env.pilot` remplace la lecture automatique de `.env` pour ces commandes. Y reprendre les réglages nécessaires. Les variables déjà exportées dans le terminal ont priorité.

```bash
cd /srv/weremote
git pull --ff-only
cp -n infrastructure/ovh.env.example .env.pilot
getent ahostsv4 hs.weaccess.pro
```

Vérifier l'IP obtenue et ajuster `.env.pilot` si la variante Traefik est retenue. Sur le VPS, utiliser Bash.

```bash
function pilote { docker compose --env-file .env.pilot "$@"; }
pilote config --quiet
pilote run --rm --no-deps headscale check all /etc/headscale/config.yaml
pilote up -d --wait headscale
pilote exec -T headscale headscale debug health
curl --fail --show-error https://hs.weaccess.pro/health
```

Le premier certificat peut prendre quelques minutes. En cas d'échec, consulter `pilote logs --tail 60 headscale` et vérifier DNS, ports et certificats. Conserver la vérification TLS. Refaire le test HTTPS depuis le poste Windows. Ne transmettre ni secrets ni URL d'inscription. Redéfinir la fonction `pilote` à chaque nouvelle session Bash. Éviter `./start.sh --headscale` et `./start.sh --cert` sur ce pilote, ces commandes réappliquent les paramètres de laboratoire.

## 3. Inscrire Windows sans clé permanente

Sur le VPS, créer une fois l'utilisateur de test.

```bash
pilote exec -T headscale headscale users create pilote
```

Sur un Windows 10 x64 de test maintenu à jour, installer le [client Tailscale](https://tailscale.com/download/windows) récent (1.86.0 minimum), vierge de tout autre réseau. Dans PowerShell administrateur, lancer les commandes suivantes.

```powershell
Resolve-DnsName hs.weaccess.pro
Invoke-RestMethod https://hs.weaccess.pro/health
tailscale version
tailscale up --login-server=https://hs.weaccess.pro --hostname=win10-test
```

Ouvrir l'URL affichée. Après vérification du poste, recopier uniquement son identifiant temporaire complet `hskey-authreq-…` dans le terminal privé du VPS. La validation interactive vaut approbation sur cette version de Headscale.

```bash
read -rsp 'Identifiant temporaire du poste > ' authid && echo
pilote exec -T headscale headscale auth register "$authid" pilote
unset authid
pilote exec -T headscale headscale nodes list
```

Sur Windows, vérifier `tailscale status`, `tailscale ip -4` et `tailscale netcheck`. Le nom attendu est `win10-test.ts.weaccess.pro`. À ce stade, le certificat du serveur de coordination est actif, ceux des postes sont encore désactivés.

## 4. Activer les certificats des postes

Si possible, déléguer `ts.weaccess.pro` à une zone DNS OVH séparée et publier ses NS dans la zone parente. Dans ce cas changer `WEREMOTE_DNS_ZONE` et les droits ci-dessous pour cette zone. Sinon conserver `weaccess.pro` si c'est bien la zone hébergée par OVH. Les droits concernent alors toute la zone, y compris les autres services.

Générer sur [OVH Europe](https://eu.api.ovh.com/createToken/) une application de test et un jeton de durée limitée avec les méthodes `GET`, `POST` et `DELETE` sur `/domain/zone/weaccess.pro/*` selon la [documentation Headscale](https://github.com/juanfont/headscale/blob/v0.30.0-alpha.1/docs/ref/dns.md#ovh). Prévoir le renouvellement du jeton. Garder les trois valeurs hors du dépôt, de la conversation et des lignes de commande.

Sur le VPS avec Docker standard exécuté par root, saisir chaque valeur à l'invite. Le conteneur lit ces fichiers en tant qu'UID 0, sans capacités Linux. Avec Docker rootless, adapter le propriétaire à l'UID hôte correspondant avant de poursuivre.

```bash
sudo install -d -m 700 -o root -g root .secrets/headscale
for name in application-key application-secret consumer-key; do
  read -rsp "$name > " value && echo
  [ -n "$value" ] || break
  printf '%s' "$value" | sudo sh -c 'umask 077; cat > "$1"' sh ".secrets/headscale/$name" || break
done
unset value
```

Après avoir enregistré les trois fichiers, ajouter **une fois** `:compose.cert.yaml` à la fin de la ligne `COMPOSE_FILE` dans `.env.pilot`, en conservant la variante choisie. Pour l'accès direct, cela donne `COMPOSE_FILE=compose.yaml:compose.direct.yaml:compose.cert.yaml`.

```bash
pilote run --rm --no-deps headscale check all /etc/headscale/config.yaml
pilote up -d --wait headscale
pilote exec -T headscale headscale debug health
```

Le contrôle hors ligne ignore le contenu des fichiers secrets. Le démarrage les lit. Seule une demande de certificat réelle valide les droits OVH et la propagation DNS.

### Si Headscale renvoie une erreur 504 lors de la validation DNS

Le profil de certificats utilise Google Public DNS pour trouver les serveurs faisant autorité. Pour choisir les résolveurs accessibles depuis le conteneur, ajouter par exemple `WEREMOTE_ACME_RESOLVERS="8.8.8.8:53 8.8.4.4:53"` dans `.env.pilot` et relancer `pilote up -d --wait headscale`. Utiliser des adresses IP séparées par une espace. Ce réglage laisse MagicDNS et les DNS des postes inchangés.

Sur le VPS avec `dig` et `nsenter`, tester les réponses depuis le réseau du conteneur. Vérifier le statut NOERROR et la liste des serveurs. Une réponse REFUSED signale un refus du résolveur. Headscale doit aussi pouvoir joindre chaque serveur faisant autorité sur le port 53 pour vérifier le TXT temporaire.

```bash
pid=$(docker inspect -f '{{.State.Pid}}' "$(pilote ps -q headscale)")
sudo nsenter -t "$pid" -n dig @8.8.8.8 weaccess.pro NS +time=3 +tries=1
```

## 5. Vérifier TailRemote

Dans PowerShell, attendre la reconnexion puis vérifier le domaine éligible. La dernière expression doit retourner `True`.

```powershell
$s = tailscale status --json | ConvertFrom-Json
$s.Self.DNSName
$s.CertDomains -contains $s.Self.DNSName.TrimEnd('.')
tailscale serve status --json
```

Si le port 7443 est libre, lancer [TailRemote Windows x64](https://github.com/LewisOrton/tailremote/releases) dans la session graphique en mode Tailscale. Relancer `tailscale serve status --json`. Attendre HTTPS sur 7443, route `/` vers `http://127.0.0.1:17581`, sans Funnel. Serve peut demander le certificat à la première connexion HTTPS. L'émission réelle puis la vidéo nécessitent encore un essai depuis un deuxième pair autorisé par une règle ciblée. Ne pas ouvrir les ports du poste sur Internet.

Pour retirer le poste, identifier son ID avec `pilote exec -T headscale headscale nodes list`, puis exécuter `pilote exec -T headscale headscale nodes unapprove ID` en remplaçant ID. Pour fermer l'accès public direct, utiliser `pilote stop headscale` et retirer les ouvertures de pare-feu. Dans la variante Traefik, retirer aussi le fichier dynamique. Révoquer les clés OVH à la fin du pilote. Conserver le volume de données.

## 6. Tester la passerelle vers TailRemote

Laisser TailRemote ouvert dans la session graphique Windows. Depuis le VPS du pilote, exécuter avec le compte qui gère Docker et le dépôt, dans le répertoire où se trouve `.env.pilot`. Utiliser Python 3.9 ou ultérieur et Docker Compose. Remplacer `win10-test` par le nom court MagicDNS si nécessaire.

```bash
cd /srv/weremote
git pull --ff-only
python3 gateway/check.py win10-test
```

**Réserver ce test à l’instance pilote avec la politique de refus initiale.** Le script modifie temporairement `infrastructure/headscale/policy.hujson` et recharge les règles sur le serveur actif. Il refuse une politique personnalisée. Ne pas modifier le fichier ni lancer un déploiement pendant le test. Aucune modification du client Windows ou des ports publics n’est nécessaire.

1. Le script compare le serveur et le domaine dans Compose à ceux du conteneur actif. Il cherche dans Headscale un poste connecté, approuvé, non expiré et portant le nom attendu.
2. Docker démarre un client Tailscale temporaire sans port publié. Une règle Headscale autorise son étiquette unique à joindre la seule IPv4 privée du poste en TCP sur 7443. Cette règle réseau donne accès à tout le service sur ce port pendant le test. Le script utilise uniquement `GET /api/status`.
3. Le script inscrit le client avec une clé à usage unique valide deux minutes, transmise sur l’entrée standard. Il vérifie le nom, l’adresse et la clé publique du poste dans la liste des pairs. La connexion TLS utilise le nom MagicDNS pour vérifier le certificat et transmettre l’en-tête Host à Serve.
4. Le résultat affiche le nombre d’écrans et les codecs annoncés. Il ne prouve pas qu’un codec a été négocié. Aucune capture, offre WebRTC, action clavier ou souris n’est demandée.
5. Le script restaure et vérifie la politique initiale puis arrête le conteneur, y compris après un échec TLS. Le client a une durée de vie maximale de trois minutes et un état en mémoire. Headscale peut encore afficher le nœud éphémère hors ligne avant son nettoyage.

Si le certificat est refusé, contrôler l’horloge et les autorités de confiance du VPS ainsi que le nom affiché par `tailscale serve status`. Pour une réponse HTTP 403, vérifier que le poste Windows voit la passerelle comme pair et que TailRemote utilise le mode Tailscale. Un poste sans écran disponible peut aussi être joignable.

### Vérifier les droits après une interruption brutale

En cas de panne ou d’arrêt forcé, vérifier le fichier et les règles actives.

```bash
git diff -- infrastructure/headscale/policy.hujson
docker compose --env-file .env.pilot exec -T headscale headscale policy get
```

Si le test est terminé, que la politique versionnée est le refus initial et que la seule modification est la règle temporaire `tag:wr-check-…`, rétablir les règles avec les commandes suivantes. Conserver toute autre modification locale.

```bash
git restore --source=HEAD -- infrastructure/headscale/policy.hujson
docker compose --env-file .env.pilot exec -T headscale headscale policy reload
docker compose --env-file .env.pilot exec -T headscale headscale policy get
```

### Reproduire le test isolé

Sur une machine de développement avec Docker, Python et OpenSSL, lancer `python3 tests/gateway.py`. Le test utilise une copie de la configuration, une base en mémoire, un réseau interne, deux clients Tailscale et un serveur HTTPS qui reproduit la réponse Windows. Il vérifie la lecture de l’état, le rejet d’un certificat non approuvé et le rétablissement des règles dans les deux cas. Il n’accède à aucun poste du pilote.
