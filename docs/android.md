# Dépanner un téléphone Android depuis WeRemote

Ce pilote vise une intervention ponctuelle en présence du client à partir d’**Android 8.0 (API 26)**. Il ne crée ni compte client ni fiche permanente. Le client voit l’organisation et l’adresse du demandeur avant de partager son écran. Les gestes sont facultatifs et chacun nécessite une confirmation sur le téléphone.

**Essais internes uniquement.** L’APK porte une signature de développement temporaire. Réserver les premiers essais à des téléphones de test, sans données personnelles. Android 8 est une cible de compatibilité ancienne. Privilégier un appareil qui reçoit encore les correctifs de sécurité.

L’[essai de l’APK 0.1.0 sous Android 8.0](https://github.com/weaccess/weremote/actions/runs/51074439072) vérifie son installation, son démarrage et l’affichage du formulaire de code sur un émulateur x86. L’affichage distant et les gestes restent à valider sur téléphone physique.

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

### Essayer les gestes

Recommencer avec un nouveau code. Avant de partager, le client coche **Autoriser les gestes avec confirmation à chaque fois** et lit les informations affichées. Si Android l’autorise, il active **WeRemote · Gestes assistés** dans les réglages d’accessibilité puis revient à l’application. Si le téléphone bloque ce service, conserver la lecture seule et guider le client oralement. Ne pas contourner les protections du téléphone.

Dans une application de test ordinaire, cliquer ou faire glisser sur l’image. Un cercle bleu indique la cible sur le téléphone. Pour un glissement, le grand cercle indique le départ et le petit cercle indique l’arrivée. Le client choisit **Appliquer**, **Refuser** ou **Arrêter**. Une proposition sans réponse est abandonnée après six secondes. Un seul geste est proposé à la fois. Les écrans système, les réglages et certaines zones proches des barres système sont exclus par précaution. Le filtrage des applications varie selon le constructeur. Ne jamais saisir de secret ou valider un paiement pendant le partage.

La fin de session demande la désactivation du service d’accessibilité. Vérifier son état après un arrêt brutal de l’application. Il ne peut pas exécuter de geste hors session. Aucun accès permanent, frappe de texte, presse-papiers, transfert de fichiers, déverrouillage ou partage sonore.

## Limites du pilote

- Une seule intervention active par contrôleur, Windows et Android confondus. La limite Android est de 20 minutes. Rotation, écran éteint, verrouillage, retrait de la projection, perte du canal ou fermeture de la fenêtre d’assistance entraînent un arrêt. Recommencer avec une nouvelle invitation.
- L’application partage des images JPEG de 1 280 pixels au maximum sur le grand côté, au plus cinq fois par seconde. La consommation de données dépend du contenu. Ce flux convient surtout à des écrans d’application peu animés.
- L’APK est en français. La console suit la langue du navigateur en français ou en anglais. Le service d’accessibilité dépend de la version Android, du constructeur, du mode d’installation et des règles du parc.
- Avant diffusion aux clients, vérifier sur des appareils physiques Android 8 et récents, d’abord en Wi-Fi puis sur réseau mobile. Tester l’accord, le refus, les gestes et leur précision, la notification d’arrêt, la révocation de session, les coupures réseau et les écrans protégés. Examiner la confidentialité et les [conditions Google Play](https://support.google.com/googleplay/android-developer/answer/10964491) pour l’accessibilité. Préparer une clé de signature durable et une distribution maîtrisée. Une compilation signée avec une autre clé exige de désinstaller le pilote précédent.

## Fonctionnement et vérifications

Le navigateur crée un code aléatoire de 120 bits. Le contrôleur ne reçoit que son empreinte et conserve l’invitation en mémoire. Le canal opérateur `/android/assist` exige le cookie de session, la bonne origine et les droits d’administration. Les droits sont contrôlés de nouveau à la connexion, au début du partage et périodiquement. Seule la route `GET /v1/android/assist` du nom principal des agents accepte le code Android sans certificat client. Les routes Windows conservent leur authentification.

Le [client Android](../android/app/src/main/java/pro/weaccess/assist/) utilise [MediaProjection](https://developer.android.com/media/grow/media-projection) et un service de premier plan. Le [lecteur](../cmd/directory/web/android.js) et le téléphone dérivent deux clés avec HKDF-SHA-256 à partir du code et de l’identifiant de session. Les images et propositions de gestes sont chiffrées séparément par AES-256-GCM avec compteurs ordonnés. Le [contrôleur](../cmd/directory/android.go) relaie les messages sans les enregistrer. Il connaît les identités et le mode de partage. Le navigateur doit faire confiance au code Web servi par la console. Les événements du journal comprennent l’opérateur, son IP et le type d’intervention.

Le [workflow Android](../.github/workflows/android.yml) compile avec Java 17, Gradle 8.13 et le SDK 36. Il vérifie les tests unitaires, Android Lint, la signature APK, le niveau minimal et le lancement sous Android 8.0. Pour un autre domaine, reconstruire avec `gradle -p android :app:assemblePilot -PdirectoryHost=directory.exemple.fr`. L’hôte de l’APK fourni est fixé à la compilation. Vérifier la provenance du paquet, le nom d’hôte, la signature et le SHA-256 avant de l’intégrer. Le script [package_console.py](../integrations/android/package_console.py) vérifie l’empreinte de l’archive GitHub Actions et extrait l’APK avec son manifeste pour la console.

L’application s’appuie sur [OkHttp](https://github.com/square/okhttp), [Okio](https://github.com/square/okio) et la bibliothèque standard [Kotlin](https://github.com/JetBrains/kotlin), sous licence Apache 2.0. Prévoir les licences et mentions de ces dépendances avec toute distribution.

Le test suivant utilise PostgreSQL, Chromium, des certificats de laboratoire et un téléphone **simulé**. Il contrôle l’invitation, le téléchargement, les deux modes, l’échange chiffré, le rejet d’un rejeu et la fermeture. Il ne valide pas les gestes sur un appareil physique. Voir les [prérequis du test Compose](securite-console.md).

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
