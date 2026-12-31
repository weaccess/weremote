# Pilote HTTPS sur une IPv4

Ce guide décrit le mode **restreint**. Pour préparer le [mode public et les invitations de nouvelles organisations](exploitation.md), commencer par la sauvegarde et le contrôle des licences.

Le contrôleur Go utilise le nom présenté au début de la connexion TLS (SNI) pour partager **TCP 443**. Le navigateur et le poste établissent chacun des connexions sortantes. Aucune redirection de port sur les postes et aucun tunnel SSH pour l’opérateur dans ce mode.

| Entrée DNS de type A | Client | Accès |
| --- | --- | --- |
| `remote.weaccess.pro` | Navigateur, console et API Web | Réseaux autorisés, puis authentification Web |
| `relay.remote.weaccess.pro` | Navigateur et téléphone pour la voix, TURN sur TLS | Mêmes réseaux, identifiants éphémères pendant une intervention |
| `directory.remote.weaccess.pro` | Agent Windows, HTTPS et WebSocket sécurisé | Certificat du poste et code unique à l’inscription, puis certificat enregistré |
| `directory.remote.weaccess.pro` | [Téléchargement de l’APK](android.md#installer-lapplication-par-qr-code) par HTTPS | Lien temporaire réservé au fichier, accessible au téléphone sans certificat client pendant cinq minutes au maximum |
| `directory.remote.weaccess.pro` | [Assistance Android](android.md), HTTPS et WSS sur `/v1/android/*` | Certificat du téléphone inscrit ou code unique pour une assistance ponctuelle. Accord local avant toute image |
| `annuaire.weaccess.pro` (facultatif) | Agents déjà inscrits | Même traitement que l’entrée des agents |

Dans la zone OVH `weaccess.pro`, saisir les sous-domaines relatifs `remote`, `directory.remote` et `relay.remote` pour les trois enregistrements A. Utiliser un TTL de 300 secondes pendant la bascule. Conserver `annuaire` pour les postes déjà inscrits.

## Clients communs au cloud et aux installations sur site

**Un seul APK Android 0.10.1 et un seul MSI Windows x64** suffisent pour toutes les installations. Configurer les trois noms DNS de chaque installation dans `.env.directory`. Par exemple, pour une entreprise dont le domaine est `exemple.fr`, adapter les lignes existantes sans changer les secrets, les paramètres SMTP et les réseaux autorisés.

```dotenv
DIRECTORY_ORIGIN=https://remote.exemple.fr
DIRECTORY_HOST=directory.remote.exemple.fr
DIRECTORY_RELAY_HOST=relay.remote.exemple.fr
```

Utiliser des noms DNS distincts en minuscules et des certificats reconnus par les appareils. Si le port HTTPS public diffère de 443, le préciser dans `DIRECTORY_ORIGIN` et adapter `DIRECTORY_PORT` à l’exposition Docker. L’invitation reprend le nom de l’annuaire et le port public. Ne pas ajouter de protocole ou de port dans `DIRECTORY_HOST`. Suivre [la procédure de bascule](#préparer-la-bascule) avant de modifier une installation existante.

1. Déployer la console et les clients à jour. Pour l’APK de diffusion, [activer la synchronisation](signature-android.md#récupération-automatique-sur-le-vps) ou préparer le transfert manuel si le serveur est hors ligne.
2. Choisir **Ajouter un poste**, la plateforme et éventuellement le site, le groupe et l’alias. Générer l’invitation. Le QR Android et le code d’enrôlement Windows incluent l’annuaire et une invitation à usage unique propre à chaque appareil. Ne pas les enregistrer dans un ticket. Supprimer les copies après utilisation.
3. Sur **Android**, scanner le QR d’inscription depuis l’application, vérifier l’adresse avant la première connexion et confirmer l’organisation. Le QR de téléchargement de l’APK reste distinct. Sans QR code, ouvrir **Saisie manuelle** et indiquer le serveur et le code WR ou les neuf chiffres de l’assistance ponctuelle.
4. Sur **Windows**, choisir **Copier le code d’enrôlement** et coller le code `WR2-…` dans le champ **Invitation**. Le champ **Serveur HTTPS** est en lecture seule. Il reste vide si le code est absent ou incorrect. Comparer le serveur à celui affiché dans la console, puis cliquer sur **Inscrire ce poste** et confirmer. La connexion commence après confirmation.
5. Le code Windows encode l’URL et un jeton à usage unique en Base64url. Cet encodage est réversible. Il ne chiffre pas l’adresse et ne garantit pas la provenance du code. Vérifier le domaine par un canal de confiance avant de confirmer. L’invitation ne donne aucun droit de prise en main.

Pour inscrire un nouveau poste, mettre à jour le contrôleur et télécharger le client Windows correspondant. Générer un nouveau code si le précédent commence par `WR1` ou contient uniquement 64 caractères. Les postes déjà inscrits conservent leur profil.

Pour une console privée, renseigner `DIRECTORY_HOST` et le port HTTPS public `DIRECTORY_PORT` dans `.env.directory`, y compris [avec un certificat PEM](annuaire.md#option-2--port-distinct-si-headscale-occupe-déjà-le-443). La création d’invitations Windows nécessite un nom DNS valide.

Un changement DNS ne migre pas un appareil déjà inscrit. Pour changer d’annuaire, utiliser **Retirer ce téléphone** ou **Réinitialiser** sous Windows, révoquer la fiche précédente si nécessaire et créer une nouvelle invitation. Lors d’un changement du domaine Web, prévoir également la réinscription des passkeys, les réglages Turnstile et la réémission des [licences liées à l’origine](licences.md).

## Pourquoi limiter les premiers essais ?

L’adresse Web utilise un certificat public. Seuls les navigateurs dont l’IP de sortie figure dans la liste autorisée peuvent joindre la page de connexion et le relais. Les comptes, les rôles et la double authentification restent obligatoires. Depuis une autre IP, la négociation TLS échoue avant l’affichage du formulaire. Un poste à dépanner peut être sur un autre réseau. Son certificat et les règles de son organisation continuent de s’appliquer.

Utiliser par exemple la sortie fixe du bureau et celle d’un VPN de l’équipe. Une IP mobile peut changer. Ne jamais ajouter le réseau entier d’un fournisseur pour compenser. Un VPN sur le poste à dépanner est inutile. La liste IP et le mode sur invitation sont indépendants. Chaque organisation peut [limiter davantage ses réseaux dans la console](comptes.md#accès-réseau-par-organisation). Son filtre complète la restriction du VPS, qui reste prioritaire.

## Préparer la bascule

1. Dans la console privée, [vérifier le compte propriétaire et le SMTP](comptes.md#migration-du-pilote). Tester la connexion par mot de passe et second facteur. Les passkeys sont liées au domaine. Il faudra en enregistrer de nouvelles. Réémettre les invitations en attente après la bascule.
2. Faire pointer les trois noms vers **la même IPv4 du VPS**. Garder l’ancien enregistrement tant que des postes l’utilisent. Publier un AAAA uniquement si IPv6 fonctionne de bout en bout.
3. Acheminer TCP 443 directement au conteneur WeRemote, sans terminaison TLS par un proxy HTTP. Laisser les ports 28788, 28789 et PostgreSQL privés. Le contrôleur vérifie l’adresse du pair TCP et ignore les en-têtes de transfert. Si un proxy ou Docker masque les adresses sources, revenir au mode privé. Autoriser l’adresse partagée du proxy rendrait le filtrage inefficace.
4. Sauvegarder la base, le volume TLS et `.env.directory`. Prévoir une interruption des prises en main. Garder une session SSH d’administration ouverte pour le retour arrière.

## Configurer le VPS existant

```sh
cd /srv/weremote
git pull --ff-only
umask 077
cp .env.directory ".env.directory.avant-https-$(date +%Y%m%d-%H%M%S)"
nano .env.directory
```

Modifier les paramètres existants sans doublon. **Remplacer 203.0.113.42 par l’IP publique de sortie du poste administrateur**, puis conserver le suffixe `/32`. Pour plusieurs réseaux, séparer les préfixes par des virgules. Conserver les secrets de base, `DIRECTORY_AUTH_KEY` et les paramètres SMTP. Ne pas relancer `init`.

```dotenv
DIRECTORY_HOST=directory.remote.weaccess.pro
DIRECTORY_ORIGIN=https://remote.weaccess.pro
DIRECTORY_RELAY_HOST=relay.remote.weaccess.pro
DIRECTORY_ACCESS_MODE=restricted
DIRECTORY_ALLOWED_CIDRS=203.0.113.42/32
DIRECTORY_LEGACY_HOST=annuaire.weaccess.pro
DIRECTORY_SIGNUP=invite
DIRECTORY_TRUST_BROWSER=false
```

Pour tester la création libre d’organisations, enregistrer `remote.weaccess.pro` dans **Cloudflare Turnstile**. Le DNS peut rester chez OVH. Utiliser un widget géré, remplir `DIRECTORY_TURNSTILE_SITE_KEY` et `DIRECTORY_TURNSTILE_SECRET` dans le même fichier puis remplacer `DIRECTORY_SIGNUP=invite` par `DIRECTORY_SIGNUP=open`. Le serveur refuse le démarrage en HTTPS si l’inscription libre est activée sans les deux clés. La vérification contrôle le nom du site et l’action `signup`. Le filtrage IP reste actif. Tester d’abord sur invitation.

Omettre `DIRECTORY_LEGACY_HOST` si aucun poste n’utilise l’ancien nom. Pour une nouvelle inscription Windows, le code WR2 configure l’adresse en lecture seule. L’alias permet de garder les profils existants. Il ne modifie pas l’adresse enregistrée sur Windows.

`DIRECTORY_RELAY_HOST` active le port partagé. Le port public vaut 443 par défaut. Sans `DIRECTORY_TLS_DIR`, le contrôleur accepte les conditions de Let's Encrypt et demande un certificat par nom à la première connexion. Seul le défi TLS-ALPN-01 échappe au filtrage IP de la console et du relais. Le pare-feu doit laisser parvenir ce défi au contrôleur. Avec `DIRECTORY_TLS_DIR`, fournir une chaîne PEM `server.crt` couvrant **tous** les noms utilisés et la clé `server.key`. Le joker `*.weaccess.pro` ne couvre pas `relay.remote.weaccess.pro` ni `directory.remote.weaccess.pro`.

```sh
./directory.sh start
./directory.sh status
```

## Vérifier depuis un réseau autorisé

```sh
curl -fsS -o /dev/null -w '%{http_code}\n' https://remote.weaccess.pro/
curl -sS -o /dev/null -w '%{http_code}\n' https://directory.remote.weaccess.pro/v1/presence
openssl s_client -connect relay.remote.weaccess.pro:443 -servername relay.remote.weaccess.pro \
  -verify_hostname relay.remote.weaccess.pro -verify_return_error -brief </dev/null
```

Attendre respectivement **200**, **401** sans certificat de poste et une chaîne TLS valide. Le relais ferme la connexion après la négociation en l’absence d’intervention. Une première émission de certificat peut nécessiter un second essai.

- Depuis une autre IP, vérifier le refus de la console et du relais, puis la présence d’un poste déjà inscrit sur l’ancien nom.
- Ouvrir `https://remote.weaccess.pro`, enregistrer une passkey, inviter un technicien de test et vérifier l’avis d’activation envoyé au propriétaire.
- Depuis **Mon compte**, générer et sauvegarder les codes de secours du pilote. Vérifier [la récupération et le journal](comptes.md#récupérer-son-accès) avec un compte secondaire. Confirmer que le lien expiré ou réutilisé est refusé et que la réinitialisation ferme les sessions.
- [Tester une intervention](controle.md#poste-windows) sans tunnel, puis retirer le partage. Répéter depuis un autre réseau autorisé. Certains réseaux inspectent TLS et bloquent TURN même sur 443.

**Retour arrière** — Restaurer les paramètres réseau précédents dans `.env.directory`, retirer les trois variables du mode partagé (relais, réseaux et alias), puis relancer `./directory.sh start`. Rouvrir les [tunnels SSH](controle.md#poste-administrateur). Conserver le nom d’origine des agents pendant les essais, car un agent inscrit uniquement sur le nouveau nom ne pourra plus le joindre en mode privé si seul l’ancien nom est servi.

## Répartition sur plusieurs machines

### PostgreSQL sur un serveur dédié

Le mode par défaut utilise le conteneur local. Sur un réseau privé, le [complément Compose](../compose.directory.external-db.yaml) permet de connecter le contrôleur à un serveur PostgreSQL distant avec vérification de la chaîne et du nom DNS (`sslmode=verify-full`). Utiliser Docker Compose 2.24.4 ou ultérieur.

1. Provisionner PostgreSQL 17 avec un certificat valide pour son nom interne. Restreindre le pare-feu et `pg_hba.conf` à l’hôte du contrôleur avec `hostssl` et SCRAM. Préparer la base `weremote` et le rôle `directory` avec le mot de passe hexadécimal `DB_APP` et les [droits du pilote](../infrastructure/directory-init.sql).
2. Pour une migration, sauvegarder la base puis interrompre les écritures pendant une fenêtre de maintenance. Arrêter uniquement le service `weremote` avant la dernière sauvegarde PostgreSQL, puis lancer `./directory.sh stop` **avant de changer la configuration**. Restaurer les données et les droits sur le nouveau serveur et conserver les volumes locaux. Le changement de configuration ne copie aucune donnée.
3. Déposer le certificat public de l’autorité PostgreSQL dans un fichier PEM lisible par l’UID 10001 sur le VPS du contrôleur. Si le fichier est créé en mode 600, appliquer par exemple `chmod 644 .secrets/postgres-ca.pem` au seul certificat public. Ne jamais placer la clé privée dans ce fichier. Conserver les clés existantes et ajouter ces lignes à `.env.directory` en adaptant les valeurs.

```dotenv
DIRECTORY_DB_HOST=postgres.internal.example
DIRECTORY_DB_PORT=5432
DIRECTORY_DB_CA=./.secrets/postgres-ca.pem
```

4. Lancer `./directory.sh start`, puis `./directory.sh status`. Avec `DIRECTORY_DB_HOST`, seul le contrôleur démarre. Vérifier la connexion du propriétaire et le parc avant de réautoriser les interventions. Un retour à la base locale après de nouvelles écritures nécessite une migration inverse.

### Console et relais

- **Console, API des agents et relais** partagent un processus avec des [plafonds de sessions simultanées](licences.md). Chaque intervention Windows reçoit ses propres identifiants TURN et ses propres sockets. Le pont WSS et TURN échangent sur la boucle locale. Changer les enregistrements DNS seuls ne suffit pas à les séparer.
- **Évolution proposée** — garder l’annuaire et les comptes dans le contrôleur, puis répartir les interventions entre des serveurs qui hébergent chacun le pont WSS et TURN. Le contrôleur devra transmettre une autorisation limitée à la session via un canal authentifié, gérer sa révocation et diriger les deux extrémités vers le même serveur. Une seconde IP n’est pas nécessaire pour le pilote.

Cette configuration est destinée à des réseaux d’opérateurs connus. Voir les [limites de sécurité](securite-console.md) avant d’élargir l’accès.
