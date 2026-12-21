# WeRemote

## Console et comptes

Avant la mise à jour, [configurer le SMTP et migrer les identifiants](docs/comptes.md). La connexion utilise l’adresse e-mail et un code (application ou e-mail), ou une clé d’accès. Le propriétaire invite les membres depuis **Utilisateurs**. [Revue de sécurité préalable à toute exposition publique](docs/securite-console.md).

## Prise en main depuis l’annuaire

Dans l’annuaire, **Se connecter** envoie une demande au poste. Après un clic sur **Partager**, Windows affiche un code à usage unique que l’administrateur saisit dans le navigateur. Le [guide du POC Windows](docs/controle.md) détaille les deux redirections SSH, les profils vidéo, le choix du moniteur, le zoom et les autorisations de partage du son et du texte.

WeRemote prépare un annuaire centralisé de postes pour une console web, en cloud multi-tenant ou sur site. Le transport autonome utilise **TailRTC**, le moteur WebRTC de [TailRemote](https://github.com/LewisOrton/tailremote).

Le client Windows x64 se télécharge depuis **Déploiement** ou **Ajouter un poste** dans la [console WeRemote](docs/console.md). Il ouvre directement WeRemote avec un seul interrupteur de disponibilité. La prise en main s’arrête au plus tard à l’expiration de la session Web. Le propriétaire du poste peut aussi [autoriser l’accès avec un mot de passe](docs/controle.md#autoriser-laccès-par-mot-de-passe) en complément de la connexion à la console.

## Inscription graphique et accord local · Étape 4C.1

Le [guide du test de consentement](docs/consentement.md) décrit le panneau Windows WeRemote, la mise à jour sans réinscription et le parcours de demande depuis l’annuaire. Le poste doit explicitement se rendre disponible. Un accord temporaire ne donne aucun accès au bureau.

## Annuaire multi-tenant · Étape 4B

Le [guide de déploiement de l’annuaire](docs/annuaire.md) décrit le contrôleur Docker Compose, PostgreSQL, la console d’administration et l’inscription depuis le [fork Windows](https://github.com/weaccess/tailremote/tree/weremote). Les [comptes individuels et les organisations](docs/comptes.md) se créent dans la console, avec vérification de l’adresse et double authentification. La console reste privée pendant le pilote. Les codes d’enrôlement sont à usage unique et les certificats de poste sont révocables. La commande de présence fonctionne au premier plan, sans accès au bureau.

Pour le paquet complet avec lanceur en ligne de commande, choisir l’artefact **tailremote-weremote-windows-x64-unsigned** dans [GitHub Actions](https://github.com/weaccess/weremote/actions/workflows/tailremote-windows.yml). Le ZIP officiel de référence ne contient pas les commandes WeRemote.

## Hôte Windows natif

L’[étape 4A](docs/windows-natif.md) compile l’application Windows x64 officielle, exécute ses tests et vérifie le paquet portable. Les compilations officielles et adaptées sont vérifiées séparément. Le pilote de mire reste disponible séparément.

## Tester un poste Windows 10 x64 distant sans Tailscale

Le [guide du pilote Windows et VPS](docs/wan.md) décrit le parcours de bout en bout. Sur le VPS, lancer `./wan.sh prepare` pour construire l’image serveur et le paquet Windows avec Docker. Cette commande laisse les ports libres. Transférer le ZIP par SCP et créer la clé du poste sous Windows. Une fois son certificat public déposé sur le VPS, `./wan.sh start` publie l’entrée WSS du serveur sur TCP 443. Prévoir un autre port si Headscale utilise déjà le 443.

Le test envoie une mire et ne donne aucun accès au bureau. Il utilise un serveur de confiance, un seul poste appairé et des sessions de 60 secondes. Les essais locaux avec les exécutables Windows sous Wine 12 ne valident pas encore la traversée de réseaux réels.

## Vérifier la reconnexion et les réseaux filtrés

Le [guide des essais réseau](docs/reseau.md) couvre la mise à jour du pilote Windows existant, le partage de connexion mobile, TCP 443 et les coupures au repos et en session. La console permet de télécharger le bilan des dix derniers essais. Sous Linux, `./autonomous.sh --network-test` simule deux coupures silencieuses avec un agent de mire sur un réseau Docker séparé.

## Prototype autonome local sans Tailscale

Le laboratoire local sépare le serveur et l’agent dans deux conteneurs Linux. L’agent ouvre une connexion WebSocket sortante avec authentification mutuelle TLS 1.3. Chromium reçoit une mire et échange un ping avec TailRTC. Aucun écran, clavier ou pointeur réel n’est utilisé.

Avec Docker Compose v2 et OpenSSL 3, lancer `./autonomous.sh` puis ouvrir le lien privé affiché. Pour un VPS, suivre les instructions de redirection des deux ports locaux. Cette étape valide la liaison en laboratoire. Les essais entre réseaux distincts restent à faire.

[Guide du prototype autonome](docs/autonome.md) · [Audit de TailRemote et suivi de la branche officielle](docs/audit-tailremote.md)

WeRemote privilégie **H.265 Main 8 bits** quand le navigateur le propose pour WebRTC à la résolution de la mire (640 × 360). Sinon, il utilise H.264. Si le navigateur refuse la réponse H.265 ou reçoit des paquets H.265 pendant trois secondes sans décoder une seule image, la console effectue un seul nouvel essai en H.264 si disponible. La lecture de fichiers HEVC sur le même poste ne garantit pas la prise en charge de H.265 dans WebRTC.

![Console du laboratoire pendant un essai](docs/weremote-clair.png)

[Voir le mode sombre](docs/weremote-sombre.png) · [Architecture et contrat](docs/architecture.md) · [Ancien pilote Headscale](infrastructure/README.md)

## Laboratoire local à un seul conteneur

Sur le poste de test, installer Git, Docker avec Compose v2 et un navigateur Chromium compatible H.264. La compilation de Go et de TailRTC se fait dans Docker. Utiliser un moteur Docker local avec des conteneurs Linux.

```sh
git clone https://github.com/weaccess/weremote.git
cd weremote
./start.sh
```

Ouvrir le lien privé affiché par le script dans Chromium sur cette machine, puis cliquer sur **Lancer le test**. Chaque redémarrage génère un nouveau lien. La réservation dure au maximum 60 secondes.

```sh
docker compose ps       # état du service
docker compose down     # arrêt et suppression du conteneur
```

Les ports TCP 8787 et 3478 sont publiés sur `127.0.0.1` uniquement. [Changer les ports, mettre à jour et diagnostiquer le service](docs/compose.md).

## Ancien pilote optionnel avec Headscale 0.30

[Déployer le pilote OVH et inscrire Windows 10 avec ou sans Traefik](docs/pilote-ovh.md)

```sh
./start.sh --headscale
```

Ce profil démarre également **Headscale v0.30.0-alpha.1** avec MagicDNS, DERP intégré et base persistante. Le mode `./start.sh --cert` active la configuration pour `tailscale cert` et le HTTPS de `tailscale serve` après mise en place d’un domaine et d’un fournisseur DNS. [Configurer le profil, tester la compatibilité avec TailRemote et arrêter les services](docs/headscale.md).

### Vérifier la connexion à un poste Windows avec Headscale

Après l’inscription du poste et l’activation de TailRemote, la [passerelle temporaire](docs/pilote-ovh.md#6-tester-la-passerelle-vers-tailremote) teste le certificat et lit les capacités du poste depuis le VPS. Elle nécessite la politique de refus initiale du pilote et autorise temporairement la connexion sur le port TCP 7443.

## Démarrer sans Docker

Environnement testé sur Linux x86-64 avec Go 1.26 ou ultérieur, Git, Make, GCC et GNU ld, CMake 3.16+, en-têtes OpenSSL 3, FFmpeg avec libx264 et libx265, et Chromium compatible H.264. La première compilation télécharge les modules Go et la révision Git de TailRemote. Le laboratoire ne nécessite aucun compte Tailscale ni VPS.

```sh
git clone https://github.com/weaccess/weremote.git
cd weremote
make lab
```

Ouvrir dans Chromium le lien privé affiché dans le terminal. Cliquer sur **Lancer le test**. Le passage à **Connecté** exige une paire ICE via TURN/TCP puis UDP, DTLS établi, au moins dix images décodées en H.265 ou H.264, deux canaux ouverts et une réponse au ping.

Le lien contient un secret temporaire propre au processus. Il disparaît de la barre d’adresse. Pour recharger la page, reprendre le lien du terminal. Fermer la session avec **Arrêter le test** puis le serveur avec Ctrl+C. La réservation expire automatiquement au bout de 60 secondes.

## Vérifier une modification

```sh
make test                         # analyse Go et tests avec détection des accès concurrents
python3 -m venv .venv
. .venv/bin/activate
python3 -m pip install -r tests/requirements.txt
make check                        # tests Go, Chromium et tests natifs TailRTC
RUNS=10 CHECK_EXPIRY=1 make e2e   # répétitions et expiration sans intervention du navigateur
```

Pour exiger un format précis pendant le test, lancer `EXPECT_CODEC=H265 make e2e` ou `EXPECT_CODEC=H264 make e2e`. Cette variable vérifie le résultat sans influencer la négociation.

Si Chromium est installé ailleurs, définir la variable `CHROMIUM` avec le chemin de son exécutable. Pour utiliser un miroir déjà présent, lancer `make check TAILREMOTE_REPO=/chemin/absolu/vers/tailremote`. La révision doit être disponible. Les fichiers générés restent dans `.build/`.

## Périmètre et licences

Le laboratoire expose un seul poste synthétique et une identité locale. Le serveur Headscale optionnel reste séparé du flux vidéo. Le pilote avec annuaire PostgreSQL et prise en main Windows est distinct du laboratoire. Les comptes individuels d’administration restent à réaliser. Garder la console et le relais TURN sur la boucle locale. Seule l’entrée WSS avec authentification mutuelle du pilote Windows est prévue pour une exposition temporaire.

TailRTC et le module web de négociation proviennent de [TailRemote v2.3.2 par Lewis Orton](https://github.com/LewisOrton/tailremote/tree/38c2dde9fd7676e7f7ddf83206569d984089899f), sous [AGPL-3.0](https://github.com/LewisOrton/tailremote/blob/38c2dde9fd7676e7f7ddf83206569d984089899f/LICENSE). La compilation native extrait les sources dans `.build/src-<révision>/` et copie la licence à côté de l’exécutable. Le relais utilise [Pion TURN](https://github.com/pion/turn) sous licence MIT. Avant diffusion, déterminer les obligations de fourniture du code source de l’ensemble et les conditions de distribution des dépendances.
