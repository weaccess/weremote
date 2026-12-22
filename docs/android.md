# Dépanner un téléphone Android depuis WeRemote

Ce pilote vise une intervention ponctuelle en présence du client à partir d’**Android 8.0 (API 26)**. Il ne crée ni compte client ni fiche permanente. Le client voit l’organisation et l’adresse du demandeur avant de partager son écran. Le client peut autoriser une seule fois les gestes pour l’application de son choix. La lecture seule reste le choix par défaut.

**Essais internes uniquement.** L’APK porte une signature de développement temporaire. Réserver les premiers essais à des téléphones de test, sans données personnelles. Android 8 est une cible de compatibilité ancienne. Privilégier un appareil qui reçoit encore les correctifs de sécurité.

**Mise à jour 0.2.0** — Désinstaller le pilote 0.1.0 avant d’installer ce nouvel APK. La signature de test change et la console attend le protocole vidéo v2. Les clients Windows ne changent pas.

L’[essai de la version 0.2.0 sur émulateur Android 8.0](https://github.com/weaccess/weremote/actions/runs/51078180430) a vérifié l’installation, le démarrage et la production d’une image clé H.264 avec MediaCodec sur une surface de test. La capture complète, les gestes et l’encodage matériel HEVC sont à vérifier sur téléphone physique.

## Mettre à jour la console

Le pilote requiert [la console HTTPS sur le port partagé](port-partage.md). Avec la configuration WeAccess déjà en place, attendre la fin des interventions puis exécuter sur le VPS

```sh
cd /srv/weremote
git pull --ff-only
./directory.sh start
./directory.sh status
```

Aucun nouveau port, compte VPS, certificat d’appareil ou service supplémentaire. La console reste soumise à la liste des IP autorisées. Le téléphone doit pouvoir joindre `directory.remote.weaccess.pro` en WebSocket sécurisé sur TCP 443, y compris depuis le réseau mobile. Il ne doit pas être ajouté à la liste des IP de la console.

## Faire un premier essai

1. Depuis un compte propriétaire ou administrateur, ouvrir **Administration → Assistance Android** sur [remote.weaccess.pro](https://remote.weaccess.pro). Les techniciens limités à un site n’ont pas accès à ces téléphones sans site.
2. Télécharger **WeRemote-Assistance.apk**. La console vérifie le SHA-256 du paquet. Transmettre le fichier au téléphone de test par un canal de confiance. Vérifier son empreinte après transfert. Respecter les restrictions d’installation du téléphone.
3. Quand le client est prêt, cliquer sur **Créer un code** et lui transmettre les six groupes de quatre caractères par un canal privé convenu avec lui. Ne jamais conserver le code dans un ticket. L’invitation expire après cinq minutes et disparaît à la première connexion.
4. Le client ouvre **WeRemote Assistance**, saisit ou colle le code et choisit **Vérifier le code**. Il vérifie l’organisation et l’adresse e-mail. Si elles sont inattendues, il arrête la session. Il dispose de deux minutes pour autoriser le partage.
5. Pour le premier essai, laisser les gestes décochés. Le client autorise les notifications, masque les notifications privées, ferme ses applications sensibles et appuie sur **Partager mon écran**. Il confirme dans l’application puis dans la fenêtre Android. Il ouvre ensuite l’application à dépanner. L’écran de WeRemote et les fenêtres protégées peuvent apparaître en noir.
6. Fermer le partage par **Arrêter** dans la notification ou par **Terminer l’assistance** dans la console. L’ancien code doit être inutilisable. Vérifier les événements dans le journal de sécurité.

### Autoriser les gestes pour une session

1. Recommencer avec un nouveau code. Avant de partager, le client coche **Autoriser les gestes dans une application pour cette session**. Il choisit une application installée par l’utilisateur dans la liste locale. Les applications système sont exclues.
2. Si Android le permet, il active **WeRemote · Gestes assistés** dans les réglages d’accessibilité et revient à WeRemote. Si ce service est bloqué, décocher les gestes et guider le client oralement. Respecter les restrictions de l’appareil.
3. Il vérifie l’adresse du support et l’application retenue puis donne son accord dans WeRemote. Android demande encore ses autorisations de projection et de notification. **L’écran entier reste visible**, y compris lorsque le client change d’application. Le client ouvre lui-même l’application choisie.
4. Attendre **Contrôle autorisé** dans la console. L’opérateur peut cliquer ou faire glisser sans nouvelle confirmation. Les gestes sont suspendus hors de l’application choisie. Vérifier la suspension en revenant à l’écran d’accueil, puis la reprise en rouvrant l’application.
5. Pour retirer l’accord, le client appuie sur **Arrêter** dans la notification. Un changement d’application cible exige une nouvelle invitation. Arrêter la session avant toute saisie confidentielle, validation de paiement ou autre opération sensible.

Le service vérifie le nom du paquet signalé par les événements d’accessibilité et l’ancienneté de l’image affichée. La détection des fenêtres peut varier selon le constructeur, les fenêtres flottantes ou le mode multi-fenêtre. Utiliser une application en plein écran pour le test. Le filtrage ne garantit pas la confidentialité du contenu visible. Les bords de l’écran sont réservés aux commandes locales.

La fin de session demande la désactivation du service d’accessibilité. Vérifier son état après un arrêt brutal de l’application. Il ne peut pas exécuter de geste hors session. Aucun accès permanent, frappe de texte, presse-papiers, transfert de fichiers, déverrouillage ou partage sonore.

## Vérifier la vidéo

La console privilégie **H.265** en mode automatique si WebCodecs annonce le décodage HEVC et si le téléphone dispose d’un encodeur matériel compatible. En cas d’indisponibilité ou d’erreur de décodage HEVC, le téléphone repasse à **H.264** sans redemander la projection. H.264 privilégie le matériel puis accepte un encodeur logiciel. Pour comparer, sélectionner **H.264** avant de créer un second code.

La ligne au-dessus de l’écran affiche le codec utilisé, le type d’encodeur du téléphone, la résolution et le débit cible. Sous Android 8 et 9, le type d’encodeur est estimé d’après son nom. À partir d’Android 10, il est signalé par Android. La disponibilité du H.265 côté navigateur dépend aussi du système, du GPU et de ses pilotes.

MediaCodec reçoit directement la surface capturée. La cible est de 30 images/s pendant le mouvement, avec un grand côté limité à 1 280 pixels. La cadence réelle dépend de l’encodeur et du contenu. Le débit démarre à 1,6 Mbit/s et évolue entre 350 kbit/s et 4 Mbit/s selon la file d’envoi, le délai de retour des images décodées et la charge du décodeur. Si l’encodeur refuse les changements, la console signale un débit fixe. La cible affichée peut différer du débit mesuré. Comparer un défilement en Wi-Fi et sur réseau mobile.

## Limites du pilote

- Une seule intervention active par contrôleur, Windows et Android confondus. La limite Android est de 20 minutes. Rotation, écran éteint, verrouillage, retrait de la projection, perte du canal ou fermeture de la fenêtre d’assistance entraînent un arrêt. Recommencer avec une nouvelle invitation.
- Le navigateur doit prendre en charge H.264 via WebCodecs. Un réseau lent peut retarder le flux WSS sur TCP. Les gestes associés à une image trop ancienne sont ignorés.
- L’APK est en français. La console suit la langue du navigateur en français ou en anglais. Le service d’accessibilité dépend de la version Android, du constructeur, du mode d’installation et des règles du parc.
- Avant diffusion aux clients, vérifier sur des appareils physiques Android 8 et récents, d’abord en Wi-Fi puis sur réseau mobile. Tester l’accord, le refus, les gestes et leur précision, la notification d’arrêt, la révocation de session, les coupures réseau et les écrans protégés. Examiner la confidentialité et les [conditions Google Play](https://support.google.com/googleplay/android-developer/answer/10964491) pour l’accessibilité. Préparer une clé de signature durable et une distribution maîtrisée. Une compilation signée avec une autre clé exige de désinstaller le pilote précédent.

## Fonctionnement et vérifications

Le navigateur crée un code aléatoire de 120 bits. Le contrôleur ne reçoit que son empreinte et conserve l’invitation en mémoire. Le canal opérateur `/android/assist` exige le cookie de session, la bonne origine et les droits d’administration. Les droits sont contrôlés de nouveau à la connexion, au début du partage et périodiquement. Seule la route `GET /v1/android/assist` du nom principal des agents accepte le code Android sans certificat client. Les routes Windows conservent leur authentification.

Le [client Android](../android/app/src/main/java/pro/weaccess/assist/) utilise [MediaProjection](https://developer.android.com/media/grow/media-projection) et un service de premier plan. Le [lecteur](../cmd/directory/web/android.js) et le téléphone dérivent trois clés avec HKDF-SHA-256 à partir du code et de l’identifiant de session. Les images vidéo, retours de décodage et gestes sont chiffrés séparément par AES-256-GCM avec compteurs ordonnés. Le [contrôleur](../cmd/directory/android.go) relaie les messages sans les enregistrer. Il connaît les identités et le mode de partage. Le navigateur doit faire confiance au code Web servi par la console. Les événements du journal comprennent l’opérateur, son IP et le type d’intervention.

Le [workflow Android](../.github/workflows/android.yml) compile avec Java 17, Gradle 8.13 et le SDK 36. Il vérifie les tests unitaires, Android Lint, la signature APK, le niveau minimal et le lancement sous Android 8.0. Pour un autre domaine, reconstruire avec `gradle -p android :app:assemblePilot -PdirectoryHost=directory.exemple.fr`. L’hôte de l’APK fourni est fixé à la compilation. Vérifier la provenance du paquet, le nom d’hôte, la signature et le SHA-256 avant de l’intégrer. Le script [package_console.py](../integrations/android/package_console.py) vérifie l’empreinte de l’archive GitHub Actions et extrait l’APK avec son manifeste pour la console.

L’application s’appuie sur [OkHttp](https://github.com/square/okhttp), [Okio](https://github.com/square/okio) et la bibliothèque standard [Kotlin](https://github.com/JetBrains/kotlin), sous licence Apache 2.0. Prévoir les licences et mentions de ces dépendances avec toute distribution.

Le test suivant utilise PostgreSQL, Chromium, des certificats de laboratoire et un téléphone **simulé**. Il utilise FFmpeg avec libx264 pour tester la première image H.264 et une image prédite. Il contrôle l’invitation, le téléchargement, les deux modes, les retours du décodeur, les gestes, le rejet d’un rejeu et la fermeture. Un échec du décodeur H.265 est simulé pour vérifier la reprise en H.264. Il ne valide pas les gestes sur un appareil physique. Voir les [prérequis du test Compose](securite-console.md).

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
