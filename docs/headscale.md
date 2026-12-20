# Headscale 0.30 et le HTTPS de TailRemote

La version intégrée est **v0.30.0-alpha.1**. Le profil de test épingle l’image officielle par version et empreinte. Prévoir une instance et une base dédiées. Ne pas monter les données d’une instance de production. La migration depuis la série 0.29 est irréversible.

Le [journal officiel de la version](https://github.com/juanfont/headscale/blob/v0.30.0-alpha.1/CHANGELOG.md#tls-certificates-for-nodes) confirme la prise en charge de `tailscale cert` et du HTTPS avec `tailscale serve`. Ces deux commandes s’exécutent sur le **client Tailscale du poste**. Headscale annonce les domaines admissibles et publie le défi DNS-01. Le client effectue la demande ACME et garde la clé privée. La version minimale du client est 1.86.0.

## Trois modes de démarrage

| Commande | Fonction |
| --- | --- |
| `./start.sh` | Console, relais TURN et mire TailRTC sur la machine locale |
| `./start.sh --headscale` | Même test et serveur Headscale séparé, MagicDNS de laboratoire, émission de certificats désactivée |
| `./start.sh --cert` | Même ensemble avec domaine et fournisseur DNS obligatoires pour les certificats des postes |

Le service Headscale a son propre réseau Docker. Le laboratoire vidéo continue de passer directement par le relais local. Il ne transite pas par Headscale. La console ne gère pas encore l’inscription des postes.

```sh
./start.sh --headscale
docker compose --profile headscale ps
docker compose exec -T headscale headscale version
docker compose exec -T headscale headscale debug health
docker compose exec -T headscale headscale nodes list
```

Le serveur écoute en HTTP sur `127.0.0.1:18085` côté hôte. Le port se modifie avec `WEREMOTE_HEADSCALE_PORT`. La configuration de laboratoire utilise les noms réservés `control.weremote.test` et `lab.weremote.test`. Elle attend un proxy HTTPS en amont et peut signaler au démarrage que l’écoute interne est en HTTP. Ce mode permet de vérifier le service sans domaine public.

Le DERP intégré est activé avec vérification des clients et sans carte de relais publique Tailscale. L’approbation des appareils est activée. La politique initiale refuse les communications entre postes. Conserver cette politique jusqu’à la définition des droits du pilote. Un certificat ne donne aucun droit de contrôle.

## Essai reproductible sans domaine

Pour les profils du [pilote OVH](pilote-ovh.md), lancer aussi `python3 tests/pilot.py`. Ce test vérifie les ports des deux variantes puis démarre Headscale en réseau isolé avec les paramètres TLS directs et des identifiants OVH fictifs. Il ne valide ni le proxy distant ni une émission de certificat.

Avec Python 3 et Docker Compose récent prenant en charge `!reset`, lancer depuis la racine du dépôt la commande suivante.

```sh
python3 tests/headscale.py
```

Le test démarre un projet temporaire isolé, sans port publié. Une fois les images téléchargées, les conteneurs n’ont pas d’accès Internet. La base reste en mémoire. Le test inscrit un client libre Tailscale 1.104.7 en mode utilisateur avec une clé jetable préapprouvée. Il vérifie le nom MagicDNS, l’adresse IPv4, le champ `CertDomains` et la configuration de Serve utilisée par [TailRemote sous Windows](https://github.com/LewisOrton/tailremote/blob/38c2dde9fd7676e7f7ddf83206569d984089899f/windows/host/Tailnet.h#L168-L196).

Le fournisseur DNS simulé est configuré avec une valeur fictive. Aucune émission de certificat, connexion HTTPS à un poste ou prise en main Windows n’est effectuée. Le test supprime ses conteneurs à la fin.

## Activer les certificats sur un domaine maîtrisé

1. Préparer une URL HTTPS pour le serveur de coordination, par exemple `https://control.example.com`. Le proxy de l’hôte doit relayer les connexions vers `127.0.0.1:18085`, y compris les mises à niveau de protocole de Headscale et DERP. Configurer un certificat valide sur ce proxy. Le certificat du serveur de coordination est distinct des certificats des postes.
2. Choisir un sous-domaine public en minuscules pour MagicDNS, par exemple `lab.example.com`. Le serveur de coordination doit être en dehors de ce sous-domaine. La zone publique qui héberge les enregistrements TXT doit être égale au domaine MagicDNS ou le contenir. Préférer une zone dédiée pour limiter les droits. Les noms figurant dans les certificats publics peuvent apparaître dans les journaux de transparence.
3. Reporter les paramètres de [l’exemple](../infrastructure/headscale.env.example) dans le fichier local `.env`. Remplacer les domaines et choisir un seul fournisseur. Les exemples couvrent Cloudflare et OVH. Voir les [paramètres DNS officiels](https://github.com/juanfont/headscale/blob/v0.30.0-alpha.1/docs/ref/dns.md) pour les autres fournisseurs.
4. Placer uniquement les secrets DNS dans le répertoire indiqué par `WEREMOTE_DNS_SECRETS`. Pour Cloudflare, le fichier `token` contient le jeton brut. Pour OVH, utiliser `application-key`, `application-secret` et `consumer-key`. Limiter les permissions aux seules opérations nécessaires sur la zone. Le répertoire est monté en lecture seule sous `/run/dns`. Préserver les références `file:` dans la variable JSON. Les valeurs d’environnement de Compose peuvent être affichées par les outils Docker.
5. Contrôler la configuration et démarrer le service avec les mêmes paramètres à chaque mise à jour.

```sh
docker compose -f compose.yaml -f compose.cert.yaml run --rm --no-deps headscale check all /etc/headscale/config.yaml
./start.sh --cert
docker compose exec -T headscale headscale debug health
```

Le contrôle hors ligne ne vérifie ni les droits DNS réels, ni la propagation, ni l’accès à l’autorité de certification. Pour un pilote entre réseaux, le proxy doit être joignable en HTTPS par les appareils. Le port STUN 3478/UDP du DERP reste interne au conteneur dans ce déploiement local. Sa publication éventuelle et les règles réseau sont à traiter séparément. Le port 3478/TCP de WeRemote sert au relais TURN du navigateur.

## Vérification sur un poste pilote

Utiliser un poste de test autorisé inscrit sur cette instance et approuvé. Vérifier `tailscale status --json`. Le nom de `Self.DNSName` sans le point final doit figurer dans `CertDomains`. TailRemote attend aussi une IPv4 privée et un client connecté.

Pour un test d’émission explicite, `tailscale cert poste.lab.example.com` demande un certificat réel pour le nom du poste et peut écrire une clé privée sur disque. Adapter le nom et protéger le répertoire. Serve peut également demander son certificat à la première connexion HTTPS. Laisser TailRemote gérer sa route et vérifier `tailscale serve status --json`. Le port 7443 doit être en HTTPS et la route racine doit viser `http://127.0.0.1:17581`, sans Funnel. Ne pas remplacer une route déjà utilisée par un autre service.

Valider ensuite la chaîne TLS depuis un pair expressément autorisé. Le navigateur sans VPN de WeRemote nécessitera encore la passerelle et les droits par session. Ne pas ouvrir directement les ports du poste sur Internet.

## Arrêt et données

```sh
docker compose --profile headscale down
```

Le volume nommé `headscale-data` conserve SQLite et les clés Noise et DERP. Sauvegarder le volume à l’arrêt avec la configuration et protéger les copies. Éviter `down -v`, qui supprime le volume. Ne pas repasser en mode `--headscale` sur une instance configurée avec `--cert` sans avoir prévu le changement de domaine.
