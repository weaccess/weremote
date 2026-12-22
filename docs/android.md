# Dépanner un téléphone Android depuis WeRemote

À partir d’**Android 8.0**, vous pouvez inscrire le téléphone dans l’annuaire ou lancer une assistance ponctuelle. L’inscription évite de transmettre un code à chaque intervention. **Le client reste présent et autorise chaque partage.** La lecture seule est activée par défaut.

## Mettre à jour la console et le téléphone

La version 0.4.0 requiert la [console HTTPS sur le port partagé](port-partage.md). Vérifier la sauvegarde PostgreSQL et attendre la fin des interventions. Sur le VPS WeAccess déjà configuré, exécuter les commandes suivantes.

```sh
cd /srv/weremote
git pull --ff-only
./directory.sh start
./directory.sh status
```

Le contrôleur applique la migration de l’annuaire au démarrage. Aucun port supplémentaire à ouvrir. Le téléphone rejoint `directory.remote.weaccess.pro` en HTTPS et WSS sur TCP 443. La liste des IP autorisées de la console reste réservée aux opérateurs. L’application ne requiert aucun compte utilisateur WeRemote sur le téléphone.

## Installer l’application par QR code

1. Dans [la console](https://remote.weaccess.pro), ouvrir **Administration → Déploiement → Android** avec un compte propriétaire ou administrateur.
2. Avec **l’appareil photo du téléphone**, scanner le QR code à côté de la version de WeRemote Assistance. Vérifier le domaine HTTPS de l’annuaire (`directory.remote.weaccess.pro` chez WeAccess) et ouvrir le lien. Le navigateur télécharge `WeRemote-Assistance.apk` sans ADB ni connexion à la console. **Nouveau QR code** remplace immédiatement le lien précédent de cette session.
3. Ouvrir le fichier depuis **Téléchargements** et confirmer l’installation. Si Android demande l’autorisation d’installer des applications inconnues, vérifier la provenance et les règles du parc. Accorder cette permission uniquement au navigateur utilisé le temps de l’installation, puis la retirer.
4. Pour [inscrire le téléphone](#inscrire-un-téléphone), sélectionner **Inscrire un téléphone** et scanner ce deuxième QR code depuis **WeRemote Assistance**. Pour une [assistance ponctuelle](#assistance-ponctuelle-sans-inscription), saisir directement les neuf chiffres dans l’application.

Le bouton **Télécharger l’APK** conserve le téléchargement sur l’ordinateur avec vérification SHA-256. Déplier **Serveur et empreinte** pour comparer l’empreinte au fichier reçu sur le téléphone. Si l’appareil photo ne lit pas les QR codes, transférer le fichier par un canal de confiance.

**Pour les tests internes**, si un pilote précédent était inscrit, retirer sa fiche avant de le désinstaller et d’installer le pilote 0.4.0. La désinstallation efface la clé de l’appareil. La signature de développement change à chaque compilation. Pour un déploiement durable, [signer la version de diffusion](#signer-la-version-de-diffusion) avant les premières inscriptions. Android traite le pilote et la version de diffusion comme deux applications distinctes.

## Inscrire un téléphone

1. Dans **Ajouter un poste**, choisir **Android 8.0+**, ou cliquer sur **Déploiement → Android → Inscrire un téléphone**. Saisir si besoin un alias, un site et un groupe. Cliquer sur **Générer le code**.
2. Le client ouvre **WeRemote Assistance → Scanner un QR code** et autorise la caméra. Sans caméra, saisir le code de la forme `WR-XXXX-XXXX-XXXX-XXXX` et toucher **Vérifier le code**. Le QR contient uniquement le même code. Le traiter comme un secret, sans capture ni copie dans un ticket.
3. Le client vérifie l’organisation, l’adresse du demandeur et l’alias, puis choisit **Inscrire**. L’invitation est à usage unique et expire après dix minutes ou à la fermeture de la session Web du demandeur. Fermer uniquement la boîte de dialogue ne révoque pas le code.
4. La console masque le QR et affiche la fiche. Le téléphone indique **En ligne**. Choisir **Activer** pour recevoir les demandes en arrière-plan et autoriser les notifications Android. Dans la confirmation ou dans la fiche de l’annuaire, cliquer sur **Se connecter**.
5. Le téléphone reçoit la demande en général sous cinq secondes. Il doit la recevoir sous 45 secondes. Le client dispose ensuite de deux minutes pour autoriser le partage. **L’inscription seule ne permet ni image ni geste.**

### Recevoir les demandes en arrière-plan

Le téléphone inscrit propose cette option au premier contact avec l’annuaire. Elle reste ensuite disponible avec **Activer les demandes en arrière-plan**. Une notification **WeRemote · Disponible** indique que le service écoute. Le client peut réduire la fenêtre ou la balayer depuis les applications récentes. Chaque demande déclenche une notification avec **Examiner** et **Refuser**. **Examiner** ouvre la vérification de l’interlocuteur. Aucun partage d’écran ne commence avant l’accord du client et la confirmation Android.

La notification permanente et l’application permettent de désactiver l’arrière-plan. Le téléphone reste alors disponible tant que l’application est au premier plan. La présence est renouvelée toutes les cinq secondes et expire sous vingt secondes en l’absence de renouvellement. Le mode d’économie d’énergie, la veille profonde, certaines surcouches et les restrictions de notifications peuvent retarder ou interrompre la réception. Après un redémarrage ou un arrêt forcé, rouvrir WeRemote. Une session interrompue exige toujours un nouvel accord.

Le [service de disponibilité](../android/app/src/main/java/pro/weaccess/assist/AvailabilityService.java) reste distinct du service de capture. Depuis Android 14 il utilise le type de service de premier plan `specialUse` pour la réception de demandes sur un annuaire auto-hébergé. Vérifier la déclaration et son acceptation par Google Play avant toute diffusion sur le magasin.

Pour dissocier le téléphone, choisir **Retirer ce téléphone** dans l’application connectée, ou révoquer sa fiche dans la console. La révocation est contrôlée pendant le partage, toutes les cinq secondes. Après une réinstallation, une perte du téléphone ou un changement du pilote vers la version de diffusion, révoquer l’ancienne fiche avant toute nouvelle inscription. L’inscription est valable au maximum un an et dans la limite de la validité du certificat.

## Assistance ponctuelle sans inscription

Pour dépanner un téléphone non inscrit, choisir **Déploiement → Android → Assistance ponctuelle** dans la console. Transmettre en privé les **neuf chiffres** en trois groupes, par exemple `012 345 678`. Les espaces et tirets sont facultatifs. Conserver les zéros en tête. Ce code expire après cinq minutes et disparaît à la première connexion. Le client le saisit dans l’application et appuie sur **Vérifier le code**. Aucune fiche n’est créée.

## Quand Android demande-t-il les autorisations ?

- **Caméra** — au premier clic sur **Scanner un QR code**. Après un refus, la saisie manuelle reste disponible. Si Android ne propose plus la demande, ouvrir **Paramètres → Applications → WeRemote Assistance → Autorisations → Appareil photo**.
- **Notifications** — à l’activation de l’arrière-plan ou à la première demande d’assistance sous Android 13 ou ultérieur. Si elles sont bloquées, le bouton de partage propose d’ouvrir les réglages. Elles permettent au client d’arrêter le partage.
- **Capture d’écran** — après confirmation du partage par le client, à chaque session. L’accessibilité est facultative et s’active manuellement pour les gestes dans l’application choisie.

## Partager et arrêter

Le client vérifie l’identité de l’opérateur, masque ses notifications privées et ferme les applications sensibles. Pour un premier essai, laisser les gestes décochés. Il autorise les notifications, appuie sur **Partager mon écran**, confirme dans WeRemote puis dans la fenêtre Android. Pendant le partage, la console peut afficher la vue **WeRemote · Partage en cours**. Les codes et les détails du compte restent masqués. Les écrans protégés par Android ou une autre application peuvent toujours apparaître en noir. Fermer la fenêtre Android laisse le partage autorisé en cours. L’arrêt reste disponible dans la notification, avec **Arrêter le partage** dans l’application et avec **Terminer l’assistance** dans la console.

### Autoriser les gestes pour une session

1. Lancer une nouvelle demande depuis la fiche ou une nouvelle invitation ponctuelle. Avant de partager, le client coche **Autoriser les gestes dans une application pour cette session**. Il choisit une application installée par l’utilisateur dans la liste locale. Les applications système sont exclues.
2. Si Android le permet, il active **WeRemote · Gestes assistés** dans les réglages d’accessibilité et revient à WeRemote. Si ce service est bloqué, décocher les gestes et guider le client oralement. Respecter les restrictions de l’appareil.
3. Il vérifie l’adresse du support et l’application retenue puis donne son accord dans WeRemote. Android demande encore ses autorisations de projection et de notification. **L’écran entier reste visible**, y compris lorsque le client change d’application. Le client ouvre lui-même l’application choisie.
4. Attendre **Contrôle autorisé** dans la console. L’opérateur peut cliquer ou faire glisser sans nouvelle confirmation. Les gestes sont suspendus hors de l’application choisie. Vérifier la suspension en revenant à l’écran d’accueil, puis la reprise en rouvrant l’application.
5. Pour retirer l’accord, le client appuie sur **Arrêter** dans la notification. Un changement d’application cible exige une nouvelle demande. Arrêter la session avant toute saisie confidentielle, validation de paiement ou autre opération sensible.

Le service vérifie le nom du paquet signalé par les événements d’accessibilité et l’ancienneté de l’image affichée. La détection des fenêtres peut varier selon le constructeur, les fenêtres flottantes ou le mode multi-fenêtre. Utiliser une application en plein écran pour le test. Le filtrage ne garantit pas la confidentialité du contenu visible. Les bords de l’écran sont réservés aux commandes locales.

La fin de session demande la désactivation du service d’accessibilité. Vérifier son état après un arrêt brutal de l’application. Il ne peut pas exécuter de geste hors session. Aucun accès permanent, frappe de texte, presse-papiers, transfert de fichiers, déverrouillage ou partage sonore.

## Vérifier la vidéo

La console privilégie **H.265** en mode automatique si WebCodecs annonce le décodage HEVC et si le téléphone dispose d’un encodeur matériel compatible. En cas d’indisponibilité ou d’erreur de décodage HEVC, le téléphone repasse à **H.264** sans redemander la projection. H.264 privilégie le matériel puis accepte un encodeur logiciel. Pour comparer, sélectionner **H.264** avant de lancer une autre demande.

La ligne au-dessus de l’écran affiche le codec utilisé, le type d’encodeur du téléphone, la résolution et le débit cible. Sous Android 8 et 9, le type d’encodeur est estimé d’après son nom. À partir d’Android 10, il est signalé par Android. La disponibilité du H.265 côté navigateur dépend aussi du système, du GPU et de ses pilotes.

MediaCodec reçoit directement la surface capturée. La cible est de 30 images/s pendant le mouvement, avec un grand côté allant jusqu’à 1 920 pixels sur encodeur matériel, dans la limite de 1 920 × 1 080 pixels au total. Le profil de repli et les encodeurs logiciels sont limités à 1 280 pixels sur le grand côté. L’encodeur demande une image clé supplémentaire environ 1,2 seconde après son démarrage si la liaison le permet. La cadence réelle dépend de l’encodeur et du contenu. Le débit démarre à 3,2 Mbit/s et évolue entre 350 kbit/s et 4 Mbit/s selon la file d’envoi, le délai de retour des images décodées et la charge du décodeur. Si l’encodeur refuse les changements, la console signale un débit fixe. La cible affichée peut différer du débit mesuré. Comparer un défilement en Wi-Fi et sur réseau mobile.

## Signer la version de diffusion

L’[archive de diffusion](../android/distribution/unsigned.json) provient de la même [compilation 0.4.0](https://github.com/weaccess/weremote/actions/runs/51099392894) que le pilote. Elle contient un APK non signé et non débogable. La clé de signature de l’éditeur est indépendante des clés créées par chaque téléphone. Elle reste sur un poste de signature de confiance, hors du dépôt, du VPS et de la CI.

Sur un poste Linux de confiance avec une copie vérifiée du dépôt, installer Python 3, le JDK et les outils Android. Si l’organisation possède déjà une clé pour `pro.weaccess.assist`, la réutiliser. Sinon, **une seule fois**, créer la clé et sauvegarder le fichier et son mot de passe séparément, dans des emplacements protégés. Les mots de passe sont demandés de manière interactive.

```sh
sudo apt install default-jdk-headless apksigner python3
umask 077
mkdir -p "$HOME/.weremote-signing"
keytool -genkeypair -storetype PKCS12 -keyalg RSA -keysize 3072 \
  -validity 10000 -alias weremote -dname "CN=WeAccess" \
  -keystore "$HOME/.weremote-signing/android.p12"
```

À chaque version, depuis la racine du dépôt, contrôler la révision Git et les empreintes des archives avec les résultats de la CI. Puis signer hors ligne.

```sh
python3 integrations/android/sign_release.py "$HOME/.weremote-signing/android.p12"
```

Le [script](../integrations/android/sign_release.py) vérifie l’archive, l’identifiant, l’hôte et le code compilé avant la signature. Il lance ensuite `apksigner verify`. Conserver l’empreinte du **certificat de signature** pour comparaison aux futures versions. La dernière ligne `DIRECTORY_ANDROID_SHA256=…` contient l’empreinte du **fichier APK**, différente à chaque livraison.

Sur le VPS, créer le répertoire de diffusion. Depuis le poste de signature, transférer uniquement le fichier `.android-release/WeRemote-Assistance-0.4.0.apk` vers ce répertoire via un canal authentifié. Ne jamais envoyer le fichier PKCS12.

```sh
cd /srv/weremote
install -d -m 755 .android-release
```

Après transfert, vérifier les droits pour l’UID 10001 du conteneur et comparer la somme avec celle du poste de signature. Ajouter ou remplacer l’unique ligne `DIRECTORY_ANDROID_SHA256=…` dans `.env.directory`, sans espace ni guillemets, puis redémarrer.

```sh
cd /srv/weremote
chmod 755 .android-release
chmod 644 .android-release/WeRemote-Assistance-0.4.0.apk
sha256sum .android-release/WeRemote-Assistance-0.4.0.apk
nano .env.directory
./directory.sh start
./directory.sh status
```

Avec cette variable, Compose monte le répertoire en lecture seule. Le contrôleur refuse de démarrer si le fichier attendu manque, si le SHA-256 diffère, si le code compilé ne correspond pas à la version ou si le serveur configuré est incompatible. Sans la variable, la console sert le pilote. Vérifier la disparition de l’avertissement de test, télécharger le fichier et comparer de nouveau son empreinte. Pour les mises à jour, conserver le même identifiant et la même clé, augmenter le `versionCode`, puis installer sur la version précédente sans la désinstaller. Vérifier que la fiche reste identique. Pour un retour arrière du serveur, conserver le contrôleur précédent, son APK signé et son empreinte ensemble.

## Limites et validation avant diffusion

- Le contrôleur accepte une intervention active à la fois, Windows et Android confondus, toutes organisations confondues. Une session Android dure au maximum 20 minutes. Rotation, écran éteint, verrouillage, retrait de la projection, perte du canal ou fermeture du lecteur dans la console entraînent un arrêt. Refaire une demande depuis la fiche.
- Le navigateur doit prendre en charge H.264 via WebCodecs. Un réseau lent peut retarder le flux WSS sur TCP. Les gestes associés à une image trop ancienne sont ignorés.
- L’APK est en français. La console suit la langue du navigateur en français ou en anglais. Le service d’accessibilité dépend de la version Android, du constructeur, du mode d’installation et des règles du parc.
- La CI sur **émulateurs Android 8 et 15** vérifie le refus puis l’autorisation de la caméra, l’ouverture du scanner, le décodage d’un QR généré, la persistance de la clé avec authentification TLS mutuelle et la production d’une image clé H.264. Un test local avec transport simulé vérifie la réception après fermeture de la fenêtre, la protection des formulaires et l’arrêt de la disponibilité. **Sur téléphones physiques**, tester le pilote puis la version signée sur Android 8 et une version récente, en Wi-Fi et sur réseau mobile. Vérifier la caméra, la saisie manuelle, le refus, la reprise après réouverture, les gestes, la notification d’arrêt, la révocation en cours de session, les pertes réseau, les écrans protégés et le repli vidéo. Vérifier aussi une mise à jour signée sur un appareil déjà inscrit.
- Garder la console sur des réseaux d’administration restreints, appliquer les correctifs du système et tester la restauration de la base. Faire revoir les autorisations, les données personnelles et le canal de distribution. Examiner les [conditions Google Play](https://support.google.com/googleplay/android-developer/answer/10964491) avant une publication. Android 8 est une cible de compatibilité ancienne. Privilégier des appareils encore maintenus.

## Fonctionnement et vérifications

Le [QR de téléchargement](../cmd/directory/android_download.go) contient un lien HTTPS généré localement, valable cinq minutes au maximum. Toute personne disposant du lien peut télécharger cet APK. Ne pas publier de capture. Le lien accepte quatre requêtes GET au total pour permettre les aperçus et les reprises de téléchargement. Les requêtes HEAD ne consomment pas ce quota. Fermer la fenêtre masque le code. Le renouveler, se déconnecter ou changer de version l’invalide.

La base conserve uniquement l’empreinte du jeton liée au manifeste de l’APK et à la session de la console. Le contrôleur vérifie les droits du compte à chaque téléchargement et journalise la première demande GET autorisée sans le lien. Ce QR code ne crée aucune fiche et ne donne aucun droit de prise en main.

**Inscription.** Le [contrôleur](../cmd/directory/phones.go) génère 80 bits aléatoires et produit le QR localement. Seule une empreinte de l’invitation est conservée en base, avec l’organisation, la session de l’administrateur et les champs de la fiche. Une transaction inscrit le téléphone et consomme l’invitation. L’APK crée une clé P-256 dans Android Keystore. L’empreinte du certificat est liée à l’organisation, dans un espace distinct des agents Windows. Le code ou QR ne peut pas changer le serveur de destination.

**Session.** Pour les deux modes, le navigateur et le téléphone échangent des clés publiques éphémères P-256 via l’annuaire et dérivent le secret de session par ECDH. Un téléphone inscrit présente également son certificat. La confiance dans l’annuaire pour l’association des clés est nécessaire. En assistance ponctuelle, le navigateur crée un code aléatoire à neuf chiffres et transmet son empreinte au contrôleur. Ce code permet de retrouver une invitation en mémoire. La clé de chiffrement est indépendante de ce code. Le contrôleur limite les tentatives de connexion Android à 20 par IP et par minute, avec un plafond global de 120 tentatives par minute pour les codes courts. Le canal opérateur `/android/assist` exige le cookie de session, la bonne origine et les droits d’administration. Les droits sont contrôlés de nouveau à la connexion, au début du partage et périodiquement. Seule la route `GET /v1/android/assist` du nom principal des agents accepte le code temporaire sans certificat client.

Le [client Android](../android/app/src/main/java/pro/weaccess/assist/) utilise [MediaProjection](https://developer.android.com/media/grow/media-projection) et un service de premier plan. Le [lecteur](../cmd/directory/web/android.js) et le téléphone dérivent trois clés avec HKDF-SHA-256 à partir du secret partagé et de l’identifiant de session. Les images vidéo, retours de décodage et gestes sont chiffrés séparément par AES-256-GCM avec compteurs ordonnés. Le [contrôleur](../cmd/directory/android.go) relaie les messages sans les enregistrer. Il connaît les identités et le mode de partage. Le navigateur doit faire confiance au code Web servi par la console. Les événements du journal comprennent l’opérateur, son IP et le type d’intervention.

Le [workflow Android](../.github/workflows/android.yml) compile avec Java 17, Gradle 8.13 et le SDK 36. Il vérifie les tests unitaires, Android Lint, la signature APK, le niveau minimal et le lancement sous Android 8.0 et 15. Pour un autre domaine, reconstruire avec `gradle -p android :app:assemblePilot :app:assembleRelease -PdirectoryHost=directory.exemple.fr`. L’hôte de l’APK fourni est fixé à la compilation. Vérifier la provenance du paquet, le nom d’hôte, la signature et le SHA-256 avant de l’intégrer. Le script [package_console.py](../integrations/android/package_console.py) vérifie les empreintes des deux archives GitHub Actions et prépare les fichiers de la console et du poste de signature.

L’application s’appuie sur [AndroidX](https://developer.android.com/jetpack/androidx), [ZXing](https://github.com/zxing/zxing), [ZXing Android Embedded](https://github.com/journeyapps/zxing-android-embedded), [OkHttp](https://github.com/square/okhttp), [Okio](https://github.com/square/okio) et la bibliothèque standard [Kotlin](https://github.com/JetBrains/kotlin), sous licence Apache 2.0. Prévoir les licences et mentions de ces dépendances avec toute distribution.

Le test suivant utilise PostgreSQL, Chromium, des certificats de laboratoire et un téléphone **simulé**. Il utilise FFmpeg avec libx264 pour tester la première image H.264 et une image prédite. Il lit les deux QR codes à l’écran, vérifie le téléchargement sans compte dans un navigateur mobile simulé, compare le SHA-256 et teste l’expiration du lien. Il contrôle l’inscription par certificat, l’isolation des organisations, la révocation en direct, le téléchargement, les deux modes, les retours du décodeur, les gestes, le rejet d’un rejeu et la fermeture. Un échec du décodeur H.265 est simulé pour vérifier la reprise en H.264. Il ne valide pas les gestes sur un appareil physique. Voir les [prérequis du test Compose](securite-console.md).

```sh
python3 -m pip install -r tests/requirements.txt
make test
WEREMOTE_CONTROL_TEST=1 WEREMOTE_SHARED_TEST=1 python3 tests/directory.py
```

## Piloter un poste depuis Android

La [console](../cmd/directory/web/) possède déjà l’annuaire adaptatif, les rôles par organisation, la double authentification, les passkeys et le [lecteur WebRTC](../cmd/directory/web/viewer.js). Conserver le même domaine HTTPS, les tickets de session et le relais TURN/TLS. Le pilote garde sa limite d’une intervention simultanée par contrôleur. Sur réseau mobile, vérifier que l’IP de sortie est autorisée pour la console **et** le relais. Une sortie VPN fixe de l’équipe convient au [pilote restreint](port-partage.md).

**Essai réalisé** — Chromium en émulation tactile, en français, avec un poste fictif et un écran simulé de 1 920 × 1 080. À 360 × 800, 390 × 844, 800 × 360 et 1 024 × 768, l’annuaire tient dans la largeur et les boutons de connexion et de sortie sont visibles. Le bouton de sortie mesure 30 pixels CSS de haut. Agrandir les zones tactiles et viser [48 dp](https://developer.android.com/guide/topics/ui/accessibility/apps) sur appareil. Cet essai de mise en page ne valide ni le décodage vidéo ni le clavier Android.

### Développement proposé

1. **Installation** — Ajouter le [manifeste Web](https://web.dev/articles/install-criteria), les icônes et leurs routes au [contrôleur](../cmd/directory/directory.go). Ouvrir la racine du site sans secret dans l’URL. Conserver les protections de session et exclure du cache hors ligne les API, données du parc, tickets et médias. Chaque installation sur site utilise sa propre origine HTTPS.
2. **Commandes tactiles** — Adapter [les gestes de TailRemote 2.4.0](https://github.com/LewisOrton/tailremote/blob/b75aa6816339f813523d1e7cfd919dca2cec2ce3/web/input-touch.js) sous AGPL. Distinguer clic, appui long, déplacement, défilement à deux doigts et zoom local. Différer le clic pour éviter qu’un pincement ne déclenche une action sur le PC. Garder la sortie accessible en plein écran.
3. **Clavier** — Tester le clavier virtuel, les accents et les touches spéciales. Le [client WeRemote](https://github.com/weaccess/tailremote/blob/42763b65ba335f774fbb293c595c84e0604de547/windows/host/rtc/Session.cpp) accepte les entrées binaires 1 à 6. Le texte Unicode de TailRemote 2.4 utilise le type 7. Le négocier explicitement avec un client compatible avant de l’envoyer. Le partage du presse-papiers reste soumis à son autorisation distincte.
4. **Mobilité** — Libérer les touches et boutons lors d’une interruption. Sur perte de session, fermer le lecteur et demander une nouvelle connexion autorisée. Tester au moins deux appareils physiques, en Wi-Fi puis 4G/5G, avec rotation, verrouillage, retour au premier plan, H.264 et H.265 si disponible. Mesurer le délai entre accord et première image effectivement affichée. Vérifier la révocation et l’isolation des organisations.

Pour Google Play, envisager ensuite une [Trusted Web Activity](https://developer.chrome.com/docs/android/trusted-web-activity/overview) signée. Chaque origine doit prouver son association avec l’application via Digital Asset Links. La PWA reste plus simple à distribuer sur des domaines clients indépendants. Le dépôt TailRemote 2.4.0 examiné ne contient aucun projet Android Gradle réutilisable.
