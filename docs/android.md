# Dépanner un téléphone Android depuis WeRemote

À partir d’**Android 8.0**, vous pouvez inscrire le téléphone dans l’annuaire ou lancer une assistance ponctuelle. L’inscription évite de transmettre un code à chaque intervention. **Le client reste présent et autorise chaque partage.** La lecture seule est activée par défaut.

## Mettre à jour la console et le téléphone

**Pour conserver l’inscription lors des futures mises à jour**, suivre la [procédure de diffusion signée](#signer-la-version-de-diffusion) avant de redémarrer la console. Dans le cloud comme sur site, [activer la récupération automatique des APK signés](signature-android.md#récupération-automatique-sur-le-vps). Sans cette option ni APK manuel, les commandes ci-dessous déploient le pilote par défaut.

La version 0.9.1 requiert la [console HTTPS sur le port partagé](port-partage.md). Vérifier la sauvegarde PostgreSQL et attendre la fin des interventions. Sur le VPS WeAccess déjà configuré, exécuter les commandes suivantes.

```sh
cd /srv/weremote
git pull --ff-only
./directory.sh start
./directory.sh status
```

Le contrôleur applique la migration de l’annuaire au démarrage. Aucun port supplémentaire à ouvrir. Le téléphone rejoint l’annuaire indiqué dans l’invitation en HTTPS et WSS, sur TCP 443 par défaut. La liste des IP autorisées de la console reste réservée aux opérateurs. L’application ne requiert aucun compte utilisateur WeRemote sur le téléphone.

## Installer l’application par QR code

En cas d’alerte, **suspendre l’installation** et [vérifier le message de Play Protect](#si-google-play-protect-bloque-linstallation). Conserver le client déjà installé tant que le nouveau paquet n’a pas été validé.

1. Dans [la console](https://remote.weaccess.pro), ouvrir **Administration → Déploiement → Android** avec un compte propriétaire ou administrateur.
2. Avec **l’appareil photo du téléphone**, scanner le QR code à côté de la version de WeRemote Assistance. Vérifier le domaine HTTPS de son annuaire et ouvrir le lien. Le navigateur télécharge `WeRemote-Assistance.apk` sans ADB ni connexion à la console. **Nouveau QR code** remplace immédiatement le lien précédent de cette session.
3. Ouvrir le fichier depuis **Téléchargements** et confirmer l’installation. Si Android demande l’autorisation d’installer des applications inconnues, vérifier la provenance et les règles du parc. Accorder cette permission uniquement au navigateur utilisé le temps de l’installation, puis la retirer.
4. Pour [inscrire le téléphone](#inscrire-un-téléphone), sélectionner **Inscrire un téléphone** et scanner ce deuxième QR code depuis **WeRemote Assistance**. Pour une [assistance ponctuelle](#assistance-ponctuelle-sans-inscription), ouvrir **Saisie manuelle** et saisir les neuf chiffres communiqués par l’administrateur.

Le bouton **Télécharger l’APK** conserve le téléchargement sur l’ordinateur avec vérification SHA-256. Déplier **Serveur et empreinte** pour comparer l’empreinte au fichier reçu sur le téléphone. Si l’appareil photo ne lit pas les QR codes, transférer le fichier par un canal de confiance.

**Pour les tests internes**, la signature de développement change à chaque compilation du pilote et une désinstallation efface la clé de l’appareil. Pour un déploiement durable, [signer la version de diffusion](#signer-la-version-de-diffusion) avant les premières inscriptions. Android traite le pilote et la version de diffusion comme deux applications distinctes.

## Inscrire un téléphone

1. Dans **Ajouter un poste**, choisir **Android 8.0+**, ou cliquer sur **Déploiement → Android → Inscrire un téléphone**. Saisir si besoin un alias, un site et un groupe. Cliquer sur **Générer le code**.
2. Le client ouvre **WeRemote Assistance → Scanner un QR code** et autorise la caméra. Le téléphone présente l’organisation annoncée, le domaine HTTPS de l’annuaire et une référence en trois groupes. Avant de toucher **Vérifier**, comparer ces trois éléments avec la console ouverte à son adresse habituelle ou avec le support appelé à un numéro déjà connu. Ne jamais communiquer le QR ni le code WR à un interlocuteur inattendu.
3. Le téléphone interroge alors l’annuaire par HTTPS. Une différence entre l’organisation annoncée et celle du serveur bloque l’inscription. Vérifier l’organisation, l’identifiant du demandeur, l’alias éventuel et l’expiration, puis choisir **Inscrire**. En cas de doute, annuler. L’invitation est à usage unique et expire après dix minutes ou à la fermeture de la session Web du demandeur. Fermer uniquement la boîte de dialogue ne révoque pas le code.
4. La console masque le QR et affiche la fiche. Le téléphone indique **En ligne**. Choisir **Activer** pour recevoir les demandes en arrière-plan et autoriser les notifications Android. Dans la confirmation ou dans la fiche de l’annuaire, cliquer sur **Se connecter**.
5. Le téléphone reçoit la demande en général sous cinq secondes. Il doit la recevoir sous 45 secondes. Le client dispose ensuite de deux minutes pour autoriser le partage. **L’inscription seule ne permet ni image ni geste.**

**Compatibilité** — le nouveau QR d’inscription nécessite la console mise à jour et l’application 0.8.4 ou ultérieure. Pour une application antérieure, cocher **QR compatible avec WeRemote 0.8.3 et antérieur** dans la console. L’ancien QR et la saisie séparée du serveur et du code WR indiquent l’organisation après vérification. Pour bénéficier de l’aperçu sans caméra, coller l’invitation complète dans **Saisie manuelle**. Le QR de téléchargement public de l’APK reste indépendant des organisations.

**Limite de la vérification** — le nom affiché est l’identifiant de l’organisation dans cet annuaire. Il n’atteste ni une raison sociale ni la propriété d’un domaine. La référence permet de comparer deux invitations indépendamment du code secret. Si une même personne fournit le QR et sa référence, elle peut fournir une fausse paire cohérente. Un certificat HTTPS protège la connexion au domaine affiché. Vérifier ce domaine auprès d’une source indépendante reste essentiel.

### Recevoir les demandes en arrière-plan

Sur le cloud WeRemote, la version 0.9.1 propose les [alertes Firebase](firebase.md) en complément de la présence HTTPS. Elles sont facultatives et désactivées par défaut. La disponibilité reste déterminée par les échanges avec l’annuaire. Sur site et sans les services Google Play, la réception HTTPS fonctionne comme avant.

Le téléphone inscrit propose cette option au premier contact avec l’annuaire. Elle reste ensuite disponible avec **Activer les demandes en arrière-plan**. Une notification **WeRemote · Disponible** indique que le service écoute. Le client peut réduire la fenêtre ou la balayer depuis les applications récentes. Chaque demande déclenche une notification avec **Examiner** et **Refuser**. **Examiner** ouvre la vérification de l’interlocuteur. Aucun partage d’écran ne commence avant l’accord du client et la confirmation Android.

**Batterie et mise en veille** — si Android optimise la batterie pour WeRemote, l’application propose une fois de modifier ce réglage sur le téléphone inscrit. Cette proposition apparaît uniquement dans l’application ouverte, lorsque la réception en arrière-plan fonctionne et qu’aucune intervention n’est en cours. **Plus tard** conserve les réglages actuels et la réception des demandes. Le bouton **Batterie · Optimisation active** permet de revoir le conseil.

1. Avec l’APK de la console, toucher **Demander l’autorisation à Android**. Android présente une confirmation propre à **WeRemote Assistance**. Accepter ou refuser dans la fenêtre système. Le refus conserve la réception en arrière-plan sans exemption et ne déclenche aucune autre demande.
2. Si le fabricant ne propose pas cette confirmation, WeRemote essaie d’ouvrir directement la fiche de l’application. Le bouton **Ouvrir la fiche de WeRemote** de la version prévue pour Google Play mène aussi à cette fiche. Dans **Batterie**, choisir **Sans restriction** ou **Ne pas optimiser** selon l’appareil.
3. Revenir dans WeRemote. Le bouton indique l’état signalé par Android. Pour revenir au réglage initial, toucher **Batterie · Optimisation désactivée** et réactiver l’optimisation depuis la fiche de l’application.

Ce réglage facultatif peut limiter les retards en veille et augmenter la consommation de batterie. Des restrictions propres au fabricant peuvent subsister. Il ne modifie ni le redémarrage ni les autorisations de partage.

Pour recevoir les demandes après extinction du téléphone, cocher **Reprendre les demandes après redémarrage**. Cette case est désactivée par défaut, y compris lors du passage depuis une version antérieure à 0.8.2. Elle apparaît sur un téléphone inscrit quand les demandes en arrière-plan sont activées. Après le premier déverrouillage, Android envoie `BOOT_COMPLETED` au [récepteur](../android/app/src/main/java/pro/weaccess/assist/BootReceiver.java). Si les notifications sont autorisées, la notification **WeRemote · Disponible** revient sans ouvrir de fenêtre. La reprise concerne uniquement les demandes. Toute intervention interrompue nécessite un nouvel accord.

Pour annuler la reprise tout en restant disponible, décocher la case. **Désactiver l’arrière-plan** depuis la notification ou retirer le téléphone de l’annuaire efface aussi ce choix. Sans réception en arrière-plan, garder l’application ouverte pour recevoir les demandes.

À partir de la version 0.8.5, mettre à jour le contrôleur **et** l’APK pour améliorer la réception écran éteint. Quand le service de réception est actif en arrière-plan, le téléphone envoie sa présence et demande à l’annuaire de différer la réponse de cinq secondes si aucune intervention n’est en attente. La réponse HTTPS déclenche la prochaine interrogation. Le téléphone évite ainsi de dépendre d’un minuteur local suspendu pendant le sommeil du processeur. Un serveur antérieur reste compatible avec le minuteur local.

Après une assistance, un téléphone dont la présence est encore valide reste **En ligne**. La fiche peut afficher brièvement **En attente du téléphone** dans la ligne **Accès**. Le bouton **Se connecter** réapparaît quand le téléphone transmet sa nouvelle clé temporaire. Chaque intervention requiert un nouvel accord.

L’annuaire conserve la limite de vingt secondes sans signe de vie. Si Android suspend le réseau, le téléphone peut encore passer hors ligne. Après un arrêt forcé, rouvrir WeRemote. Si la notification ne revient pas, vérifier les autorisations de notification et les restrictions de démarrage du fabricant. L’économie d’énergie et la veille profonde peuvent retarder ou interrompre la réception.

Le [service de disponibilité](../android/app/src/main/java/pro/weaccess/assist/AvailabilityService.java) reste distinct du service de capture. Depuis Android 14 il utilise le type de service de premier plan `specialUse` pour la réception de demandes sur un annuaire auto-hébergé. Vérifier la déclaration et son acceptation par Google Play avant toute diffusion sur le magasin.

Pour dissocier le téléphone, choisir **Retirer ce téléphone** dans l’application connectée, ou révoquer sa fiche dans la console. La révocation est contrôlée pendant le partage, toutes les cinq secondes. Après une réinstallation, une perte du téléphone ou un changement du pilote vers la version de diffusion, révoquer l’ancienne fiche avant toute nouvelle inscription. Les inscriptions restent valables jusqu’à révocation. Voir [Identité des appareils](console.md#identité-des-appareils) pour la migration des anciennes inscriptions.

Pour vérifier sur le téléphone, activer les demandes en arrière-plan, éteindre l’écran pendant deux minutes et vérifier la dernière présence dans le parc. Envoyer une demande depuis la console, puis vérifier sa notification sur le téléphone. Refaire le test après une période de veille prolongée, sur batterie et sur le réseau habituel. Le déverrouillage local et l’accord du client restent nécessaires.

## Affichage dans le navigateur

La première image occupe l’espace disponible en conservant ses proportions. Utiliser **Adapter**, le zoom de 125 à 300 % ou le plein écran si le navigateur le permet. Après agrandissement, le bouton à quatre flèches permet de déplacer l’image sans envoyer de geste au téléphone. Le désactiver pour reprendre les gestes autorisés.

À la fin de la session, la console revient au parc en conservant les filtres. Un message confirme la fin et la ligne du téléphone reste sélectionnée si elle est visible. **Déploiement** reste accessible depuis le menu.

## Assistance ponctuelle sans inscription

Seul un administrateur connecté peut lancer une intervention Android. Le téléphone n’a pas besoin d’être inscrit pour une assistance ponctuelle.

Avant le partage, vérifier l’adresse du compte et son organisation. Pendant l’intervention, utiliser **Qui voit mon écran ?** ou développer la notification. L’application protège la fenêtre d’identité contre la capture.

**Code fourni par l’administrateur** — Pour inviter un téléphone depuis la console, choisir **Déploiement → Android → Assistance ponctuelle** dans la console. Transmettre en privé le serveur HTTPS et les **neuf chiffres** en trois groupes, par exemple `012 345 678`. Les espaces et tirets sont facultatifs. Conserver les zéros en tête. Ce code expire après cinq minutes et disparaît à la première connexion. Le client ouvre **Saisie manuelle**, vérifie le serveur, saisit le code dans l’application et appuie sur **Vérifier le code**. Aucune fiche n’est créée.

## Quand Android demande-t-il les autorisations ?

- **Caméra** — au premier clic sur **Scanner un QR code**. En cas de refus ou de caméra indisponible, le formulaire de saisie manuelle s’ouvre automatiquement. Si Android ne propose plus la demande, ouvrir **Paramètres → Applications → WeRemote Assistance → Autorisations → Appareil photo**.
- **Notifications** — à l’activation de l’arrière-plan ou à la première demande d’assistance sous Android 13 ou ultérieur. Si elles sont bloquées, le bouton de partage propose d’ouvrir les réglages. Elles permettent au client d’arrêter le partage.
- **Capture d’écran** — après confirmation du partage par le client, à chaque session. L’accessibilité est facultative et s’active manuellement pour les gestes dans l’application choisie.

## Partager et arrêter

Le client vérifie l’identité de l’opérateur, masque ses notifications privées et ferme les applications sensibles. Pour un premier essai, laisser les gestes décochés. Il autorise les notifications, appuie sur **Partager mon écran**, confirme dans WeRemote puis dans la fenêtre Android. Pendant le partage, la console peut afficher la vue **WeRemote · Partage en cours**. Les codes et les détails du compte restent masqués. Les écrans protégés par Android ou une autre application peuvent toujours apparaître en noir. Fermer la fenêtre Android laisse le partage autorisé en cours. L’arrêt reste disponible dans la notification, avec **Arrêter le partage** dans l’application et avec **Terminer l’assistance** dans la console.

### Guider le client en lecture seule

Le technicien peut cliquer sur l’image pour **indiquer une zone**. Le client effectue lui-même le geste dans les réglages ou l’application ouverte. Le téléphone indique la région visée ou affiche un repère dans une miniature avec **Afficher le repère flottant** si Android prend en charge le mode image dans l’image. Ce mode utilise le partage d’écran et fonctionne sans activer le service d’accessibilité. Les écrans protégés par Android peuvent rester invisibles.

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

## Si Google Play Protect bloque l’installation

**Suspendre l’installation et conserver Play Protect activé.** Noter le message exact, la version d’Android, le modèle et la provenance du fichier. Garder l’application déjà installée et ses données. Ne pas demander au client de réduire les protections du téléphone.

| Message affiché | Vérification à effectuer |
| --- | --- |
| « Appli bloquée pour protéger votre appareil » avec mention de données sensibles | Sur certains marchés, la protection contre la fraude bloque les applications téléchargées par navigateur lorsqu’elles déclarent un service d’accessibilité. WeRemote utilise ce service pour les gestes autorisés. La lecture seule conserve la même déclaration dans le manifeste. |
| « Application dangereuse bloquée » | Suspendre la diffusion du fichier concerné. Comparer son SHA-256 à celui de la version approuvée, vérifier le certificat et examiner le motif de sécurité indiqué par Google. |
| « Analyse d’appli recommandée » | L’application est inconnue de Google. Si les règles de l’organisation le permettent, utiliser l’analyse proposée par Play Protect et attendre le résultat. |
| Installation interdite par l’administrateur | Consulter la politique du parc et l’administrateur de l’appareil. |

L’empreinte du fichier téléchargé figure dans **Administration → Déploiement → Android → Serveur et empreinte**. Pour le fichier récupéré sur le téléphone, calculer `sha256sum WeRemote-Assistance.apk` ou `Get-FileHash .\WeRemote-Assistance.apk -Algorithm SHA256` sous PowerShell. Une empreinte identique permet de confirmer que le fichier correspond au paquet attendu. Cela ne garantit pas son acceptation par Play Protect.

Consulter les [consignes de Google sur les avertissements Play Protect](https://developers.google.com/android/play-protect/warning-dev-guidance?hl=fr). Si l’examen de la version exacte conclut à une erreur de classement, l’éditeur peut [demander un réexamen à Google](https://support.google.com/googleplay/android-developer/contact/protectappeals). Ne jamais joindre de clé privée, code d’inscription ou lien de téléchargement de la console.

### Identifier le fichier signalé

Références du **pilote 0.4.0 intégré à la console** lors de la [livraison initiale](https://github.com/weaccess/weremote/blob/886000be4f36f632b5d6da7d24c301d970abde31/cmd/directory/web/android.json). Les utiliser uniquement si le SHA-256 du fichier signalé correspond exactement.

| Élément | Valeur |
| --- | --- |
| Paquet | `pro.weaccess.assist.pilot` |
| Version | `0.4.0` · `versionCode 5` |
| SHA-256 de l’APK | `80519e57ee4cd50274c654467e1fd11c4290c46bc79cfabb07007815e0bdbf9e` |
| SHA-256 du certificat de test | `d7c25b7d9d821869d860433e63f24dc91d4bd63e2390f7e2c2eccc455c684b73` |

Pour l’examen, préciser que le [service d’accessibilité](../android/app/src/main/java/pro/weaccess/assist/TouchService.java) applique des gestes demandés par un opérateur dans l’application choisie par le client. Il vérifie le nom de l’application active et n’a pas accès à l’arborescence des fenêtres. La capture par MediaProjection, autorisée séparément, peut montrer l’écran entier. Le [manifeste](../android/app/src/main/AndroidManifest.xml) prévoit l’affichage des notifications de WeRemote. Il ne demande ni écoute des notifications des autres applications ni accès aux SMS.

## Préparer un test fermé sur Google Play

Le [dossier de publication](google-play/README.md) contient les visuels, les textes de la fiche et les vérifications avant dépôt.

Pour les téléphones des clients, privilégier un test contrôlé auprès d’un groupe invité avant d’élargir la diffusion. Le dépôt ne publie rien automatiquement sur Google Play. Une publication requiert le compte développeur de l’éditeur, ses déclarations de conformité et l’examen de Google.

1. **Décider de la signature avant la première inscription durable.** Le paquet est `pro.weaccess.assist`. Pour distribuer aussi des APK signés localement, [créer ou reprendre la clé de l’éditeur](#signer-la-version-de-diffusion) et configurer [Play App Signing](https://developer.android.com/studio/publish/app-signing) avec la même clé de signature d’application via la procédure officielle de transfert chiffré. Si la clé de signature a été générée par Google, conserver les distributions signées par Google pour les appareils de cette série. Une clé d’import séparée sert à envoyer les bundles à Google. Le certificat utilisé pour les mises à jour est celui de signature de l’application.
2. **Récupérer le bundle** de la [compilation Android validée](https://github.com/weaccess/weremote/actions/workflows/android.yml). L’archive `weremote-android-play-unsigned` contient `app-release.aab` et reste disponible sept jours. Contrôler sa révision et son empreinte avec les résultats de la compilation. Le format AAB est destiné à Play Console. Il ne s’installe pas sur le téléphone.
3. **Signer le bundle avec la clé d’import** depuis le poste de confiance. Utiliser Android Studio ou `jarsigner` selon les [instructions Android](https://developer.android.com/build/building-cmdline#bundle_build_gradle). Conserver la clé d’import, la clé de signature de l’application et leurs mots de passe hors du dépôt. Vérifier la signature du bundle et l’empreinte du certificat d’import avant l’envoi.
4. **Préparer le dossier de vérification** avec la politique de confidentialité, les données collectées et leur suppression, les autorisations, les services de premier plan, un accès de démonstration isolé et une vidéo du parcours de consentement. Déclarer l’usage de [l’API d’accessibilité](https://support.google.com/googleplay/android-developer/answer/10964491?hl=fr) pour l’assistance à distance. Montrer la lecture seule, l’information sur le partage de l’écran entier, le choix local de l’application autorisée pour les gestes, le refus et l’arrêt. Vérifier le traitement des écrans sensibles.
5. **Créer un [test fermé](https://support.google.com/googleplay/android-developer/answer/9845334?hl=fr)** dans Play Console après avoir traité le motif de blocage. Tester ensuite deux livraisons successives avec des `versionCode` croissants et contrôler la conservation de la fiche du téléphone. Une distribution par Google Play ne garantit pas la levée d’une alerte.

## Signer la version de diffusion

**L’inscription survit aux mises à jour de la version de diffusion.** Android conserve les données et la clé privée du téléphone quand le paquet `pro.weaccess.assist` garde sa signature. L’APK pilote 0.9.1 (`pro.weaccess.assist.pilot`) a été signé par une clé de test temporaire. Son passage à la version de diffusion demande une dernière inscription. Attendre d’avoir publié et vérifié la version de diffusion avant de retirer le pilote.

### Préparer le poste de signature

Sur un ordinateur de confiance sous Debian, Ubuntu ou WSL, utiliser une copie vérifiée du dépôt. En mode manuel, la clé privée de l’éditeur reste sur cet ordinateur, hors du dépôt, du VPS et de la CI. Pour signer automatiquement les compilations de `main`, [configurer l’environnement GitHub Actions protégé](signature-android.md) après avoir sauvegardé la clé. Elle est distincte de la clé créée par chaque téléphone. Pour la première utilisation, installer les outils suivants.

```sh
sudo apt update
sudo apt install git python3 default-jdk-headless apksigner aapt openssh-client
```

Le VPS a besoin de Python 3, du dépôt dans `/srv/weremote` et du fichier `.env.directory` déjà configuré. Le compte SSH doit pouvoir écrire dans ce répertoire. Vérifier l’empreinte de l’hôte SSH par un canal indépendant. Dans les exemples ci-dessous, adapter le nom d’hôte et le port.

### Publier une version

**1. Sur le VPS**, mettre le dépôt à jour. Laisser le contrôleur actuel tourner pendant la préparation de l’APK.

```sh
cd /srv/weremote
git pull --ff-only
git rev-parse HEAD
```

**2. Sur le poste de signature**, à la racine du dépôt, exécuter `git pull --ff-only` et vérifier que `git rev-parse HEAD` donne la même révision. Contrôler les empreintes des archives avec les résultats de la CI. L’[archive de diffusion](../android/distribution/unsigned.json) contient l’APK non signé de la [compilation 0.9.1](https://github.com/weaccess/weremote/actions/runs/51616151767).

Si l’organisation n’a **jamais** signé la version de diffusion, initialiser la clé une seule fois. Saisir le mot de passe aux invites.

```sh
python3 integrations/android/sign_release.py --init --deploy codex@vps.exemple.fr --port 32133
```

**Sauvegarder immédiatement** le dossier `~/.weremote-signing/` dans un emplacement protégé, puis le mot de passe séparément. Le fichier `android.p12` contient la clé privée. Le fichier `weremote-android.json` conserve l’empreinte du certificat, le serveur, le numéro de version et l’empreinte de l’APK. Actualiser la sauvegarde après chaque publication. En cas de perte du poste, restaurer le dossier avant de signer à nouveau. Une nouvelle clé imposerait une nouvelle installation.

**Pour chaque nouvelle version ou pour reprendre un transfert interrompu**, relancer sans `--init`.

```sh
python3 integrations/android/sign_release.py --deploy codex@vps.exemple.fr --port 32133
```

Si une clé existe déjà ailleurs, préciser son chemin après `sign_release.py` et, si nécessaire, `--alias nom`. Pour reprendre une diffusion autrefois configurée à la main avec `DIRECTORY_ANDROID_SHA256`, enregistrer d’abord la version actuellement diffusée avec cette clé. Le SHA-256 doit correspondre exactement à l’APK configuré. En cas d’écart, conserver l’ancienne diffusion et vérifier les fichiers de signature.

Le [script de signature](../integrations/android/sign_release.py) contrôle l’archive, l’identifiant du paquet, le serveur, le code compilé et le `versionCode`. Il vérifie ensuite la signature avec `apksigner`. Un changement de certificat ou un nouvel APK sans augmentation du `versionCode` bloque la publication. Le fichier signé est conservé dans `.android-release/`. Sans `--deploy`, la signature reste locale.

Avec `--deploy`, SSH transmet uniquement l’APK signé et ses métadonnées publiques. Le [script de réception](../integrations/android/receive_release.py) contrôle le transfert et la cohérence avec la version attendue, puis met à jour `.env.directory`. Il conserve une seconde copie de l’empreinte du certificat vérifiée sur le poste de signature. Le SHA-256 du **fichier** change à chaque version. Le SHA-256 du **certificat** reste fixe.

**3. Sur le VPS**, après confirmation du transfert et en dehors des interventions, redémarrer la console.

```sh
cd /srv/weremote
./directory.sh start
./directory.sh status
```

Le démarrage vérifie l’APK attendu avant de remplacer le contrôleur. Compose monte le dossier en lecture seule. Sans configuration Android, la console sert le pilote. Dans **Administration → Déploiement → Android**, vérifier la disparition de l’avertissement de test et comparer le SHA-256 affiché à celui du poste de signature.

**4. Sur le téléphone**, suivre le cas correspondant.

- **Depuis le pilote**, installer la version de diffusion approuvée. Les deux applications ont des identifiants distincts. Une fois la nouvelle installation vérifiée, retirer l’ancienne inscription, désinstaller uniquement le pilote puis inscrire la version de diffusion une dernière fois.
- **Depuis une version de diffusion**, ouvrir le nouvel APK, choisir **Mettre à jour** puis rouvrir WeRemote. Vérifier que la même fiche revient en ligne. En cas de refus, conserver l’application et ses données, puis contrôler la signature et le numéro de version.

Pour chaque nouvelle livraison, augmenter `versionCode` et modifier `versionName` dans [build.gradle](../android/app/build.gradle). Conserver ensemble le contrôleur précédent, son APK signé et sa configuration pour pouvoir restaurer le serveur. L’inscription peut toujours expirer, être révoquée ou être effacée par une désinstallation ou un effacement des données.

## Limites et validation avant diffusion

- Les interventions Windows et Android partagent les mêmes [plafonds de sessions](licences.md). Une session Android dure au maximum 20 minutes. Rotation, écran éteint, verrouillage, retrait de la projection, perte du canal ou fermeture du lecteur dans la console entraînent un arrêt. Refaire une demande depuis la fiche.
- Le navigateur doit prendre en charge H.264 via WebCodecs. Un réseau lent peut retarder le flux WSS sur TCP. Les gestes associés à une image trop ancienne sont ignorés.
- L’APK est en français. La console suit la langue du navigateur en français ou en anglais. Le service d’accessibilité dépend de la version Android, du constructeur, du mode d’installation et des règles du parc.
- Le [test de mise à jour](https://github.com/weaccess/weremote/actions/runs/51616151767) sur **émulateurs Android 8 et 15** installe deux versions de test successives par `adb install -r` et vérifie l’inscription simulée, le serveur personnalisé, la préférence de disponibilité, le certificat et une signature avec la clé du téléphone après la mise à jour. La CI vérifie aussi le refus puis l’autorisation de la caméra, l’ouverture du scanner, le décodage d’un QR généré, la persistance de la clé avec authentification TLS mutuelle et la production d’une image clé H.264. Un test local avec transport simulé vérifie la réception après fermeture de la fenêtre, la protection des formulaires et l’arrêt de la disponibilité.
- Le test de batterie vérifie le report, la réouverture et le maintien de la réception. Il intercepte les deux actions Android, vérifie le nom du paquet ciblé et simule l’acceptation et le refus sans modifier les réglages de l’émulateur. Vérifier les intitulés du fabricant et la réception en veille sur téléphone physique.
- Le scénario de redémarrage vérifie le choix explicite, son effacement depuis la notification et la reprise sur un émulateur éteint puis rallumé, avec inscription simulée. Il contrôle que seul le service de disponibilité revient au premier plan, sans fenêtre ni capture.
- **Sur téléphones physiques**, tester le pilote puis la version signée sur Android 8 et une version récente, en Wi-Fi et sur réseau mobile. Vérifier la caméra, la saisie manuelle, le refus, la reprise après réouverture, les gestes, la notification d’arrêt, la révocation en cours de session, les pertes réseau, les écrans protégés et le repli vidéo. Vérifier aussi une mise à jour signée sur un appareil déjà inscrit et la réception après un premier déverrouillage, avec puis sans reprise activée.
- Garder la console sur des réseaux d’administration restreints, appliquer les correctifs du système et tester la restauration de la base. Faire revoir les autorisations, les données personnelles et le canal de distribution. Examiner les [conditions Google Play](https://support.google.com/googleplay/android-developer/answer/10964491) avant une publication. Android 8 est une cible de compatibilité ancienne. Privilégier des appareils encore maintenus.

## Fonctionnement et vérifications

En mode déploiement, le [QR de téléchargement](../cmd/directory/android_download.go) contient un lien HTTPS généré localement, valable cinq minutes au maximum. Toute personne disposant du lien peut télécharger cet APK. Ne pas publier de capture. Le lien accepte quatre requêtes GET au total pour permettre les aperçus et les reprises de téléchargement. Les requêtes HEAD ne consomment pas ce quota. Fermer la fenêtre masque le code. Le renouveler, se déconnecter ou changer de version l’invalide.

La base conserve uniquement l’empreinte du jeton liée au manifeste de l’APK et à la session de la console. Le contrôleur vérifie les droits du compte à chaque téléchargement et journalise la première demande GET autorisée sans le lien. Ce QR code ne crée aucune fiche et ne donne aucun droit de prise en main.

**Référence de l’invitation.** Le QR Android WR2 transporte uniquement le domaine avec son port éventuel, l’organisation et le code à usage unique. L’application et la console calculent chacune les douze premiers caractères hexadécimaux d’une empreinte SHA-256 portant sur le serveur, l’organisation et la preuve de l’invitation, avec un préfixe propre à cet usage. Aucun secret supplémentaire ne donne accès au poste. Aucun nom de technicien, e-mail ou alias ne figure dans le QR. La comparaison ne remplace ni la vérification du serveur ni l’accord local.

**Inscription.** Le [contrôleur](../cmd/directory/phones.go) génère 80 bits aléatoires et produit le QR localement. Seule une empreinte de l’invitation est conservée en base, avec l’organisation, la session de l’administrateur et les champs de la fiche. Une transaction inscrit le téléphone et consomme l’invitation. L’APK crée une clé P-256 dans Android Keystore. L’empreinte du certificat est liée à l’organisation, dans un espace distinct des agents Windows. Une inscription existante ne peut pas être remplacée par un QR. Retirer le téléphone avant de l’inscrire sur un autre serveur. Les anciens QR contenant seulement un code utilisent le serveur saisi, avec confirmation.

**Session.** Dans chaque mode, le navigateur et le téléphone échangent des clés publiques éphémères P-256 via l’annuaire et dérivent le secret de session par ECDH. Un téléphone inscrit présente également son certificat. La confiance dans l’annuaire pour l’association des clés est nécessaire. Pour les invitations créées dans Déploiement, le navigateur crée un code aléatoire à neuf chiffres et transmet son empreinte au contrôleur. Ce code permet de retrouver une invitation en mémoire. La clé de chiffrement est indépendante de ce code. Le contrôleur limite les tentatives de connexion Android à 20 par IP et par minute, avec un plafond global de 120 tentatives par minute pour les codes courts. Le canal opérateur `/android/assist` exige le cookie de session, la bonne origine et les droits d’administration. Les droits sont contrôlés de nouveau à la connexion, au début du partage et périodiquement. Ces invitations utilisent `GET /v1/android/assist` sur le nom principal des agents.

Le [client Android](../android/app/src/main/java/pro/weaccess/assist/) utilise [MediaProjection](https://developer.android.com/media/grow/media-projection) et un service de premier plan. Le [lecteur](../cmd/directory/web/android.js) et le téléphone dérivent des clés distinctes avec HKDF-SHA-256 à partir du secret partagé et de l’identifiant de session. Les images vidéo, retours de décodage, repères visuels et gestes sont chiffrés séparément par AES-256-GCM avec compteurs ordonnés. Le [contrôleur](../cmd/directory/android.go) relaie les messages sans les enregistrer. Il connaît les identités et le mode de partage. Le navigateur doit faire confiance au code Web servi par la console. Les événements du journal comprennent l’opérateur, son IP et le type d’intervention.

La tâche `:app:assembleRelease -PconsoleApk=true` produit l’APK de la console. L’APK pilote et cet APK déclarent `REQUEST_IGNORE_BATTERY_OPTIMIZATIONS` pour permettre une [confirmation Android ciblée](https://developer.android.com/reference/android/provider/Settings#ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS) après un appui local. Compiler le bundle Google Play séparément avec `:app:bundleRelease` sans cette option. La CI vérifie les permissions des deux APK et du bundle. Le code DEX reste identique entre l’APK de diffusion et le bundle.

Le [workflow Android](../.github/workflows/android.yml) compile avec Java 17, Gradle 8.13 et le SDK 36. Il vérifie les tests unitaires, Android Lint, la signature APK, le niveau minimal et le lancement sous Android 8.0 et 15. Depuis la version 0.8.0, [une même application fonctionne sur tous les domaines](port-partage.md#clients-communs-au-cloud-et-aux-installations-sur-site). La compilation conserve un serveur par défaut pour les mises à jour des profils existants. Vérifier la provenance du paquet, le nom d’hôte, la signature et le SHA-256 avant de l’intégrer. Le script [package_console.py](../integrations/android/package_console.py) vérifie les empreintes des trois archives GitHub Actions (pilote, APK de diffusion et bundle Play) et prépare les fichiers de la console et du poste de signature.

L’application s’appuie sur [AndroidX](https://developer.android.com/jetpack/androidx), [ZXing](https://github.com/zxing/zxing), [ZXing Android Embedded](https://github.com/journeyapps/zxing-android-embedded), [OkHttp](https://github.com/square/okhttp), [Okio](https://github.com/square/okio) et la bibliothèque standard [Kotlin](https://github.com/JetBrains/kotlin), sous licence Apache 2.0. Prévoir les licences et mentions de ces dépendances avec toute distribution.

Le test suivant utilise PostgreSQL, Chromium, des certificats de laboratoire et un téléphone **simulé**. Il utilise FFmpeg avec libx264 pour tester la première image H.264 et une image prédite. Il lit les deux QR codes à l’écran, vérifie le téléchargement temporaire par QR code dans un navigateur mobile simulé, compare le SHA-256 et teste l’expiration du lien. Il contrôle l’inscription par certificat, l’isolation des organisations, la révocation en direct, le téléchargement, les deux modes, les retours du décodeur, les gestes, le rejet d’un rejeu et la fermeture. Un échec du décodeur H.265 est simulé pour vérifier la reprise en H.264. Il ne valide pas les gestes sur un appareil physique. Voir les [prérequis du test Compose](securite-console.md).

```sh
python3 -m pip install -r tests/requirements.txt
make test
WEREMOTE_CONTROL_TEST=1 WEREMOTE_SHARED_TEST=1 python3 tests/directory.py
```

## Piloter un poste depuis Android

La [console](../cmd/directory/web/) possède déjà l’annuaire adaptatif, les rôles par organisation, la double authentification, les passkeys et le [lecteur WebRTC](../cmd/directory/web/viewer.js). Conserver le même domaine HTTPS, les tickets de session et le relais TURN/TLS. Ouvrir chaque intervention dans un onglet distinct. Sur réseau mobile, vérifier que l’IP de sortie est autorisée pour la console **et** le relais. Une sortie VPN fixe de l’équipe convient au [pilote restreint](port-partage.md).

**Essai réalisé** — Chromium en émulation tactile, en français, avec un poste fictif et un écran simulé de 1 920 × 1 080. À 360 × 800, 390 × 844, 800 × 360 et 1 024 × 768, l’annuaire tient dans la largeur et les boutons de connexion et de sortie sont visibles. Le bouton de sortie mesure 30 pixels CSS de haut. Agrandir les zones tactiles et viser [48 dp](https://developer.android.com/guide/topics/ui/accessibility/apps) sur appareil. Cet essai de mise en page ne valide ni le décodage vidéo ni le clavier Android.

### Développement proposé

1. **Installation** — Ajouter le [manifeste Web](https://web.dev/articles/install-criteria), les icônes et leurs routes au [contrôleur](../cmd/directory/directory.go). Ouvrir la racine du site sans secret dans l’URL. Conserver les protections de session et exclure du cache hors ligne les API, données du parc, tickets et médias. Chaque installation sur site utilise sa propre origine HTTPS.
2. **Commandes tactiles** — Adapter [les gestes de TailRemote 2.4.0](https://github.com/LewisOrton/tailremote/blob/b75aa6816339f813523d1e7cfd919dca2cec2ce3/web/input-touch.js) sous AGPL. Distinguer clic, appui long, déplacement, défilement à deux doigts et zoom local. Différer le clic pour éviter qu’un pincement ne déclenche une action sur le PC. Garder la sortie accessible en plein écran.
3. **Clavier** — Tester le clavier virtuel, les accents et les touches spéciales. Le [client WeRemote](https://github.com/weaccess/tailremote/blob/42763b65ba335f774fbb293c595c84e0604de547/windows/host/rtc/Session.cpp) accepte les entrées binaires 1 à 6. Le texte Unicode de TailRemote 2.4 utilise le type 7. Le négocier explicitement avec un client compatible avant de l’envoyer. Le partage du presse-papiers reste soumis à son autorisation distincte.
4. **Mobilité** — Libérer les touches et boutons lors d’une interruption. Sur perte de session, fermer le lecteur et demander une nouvelle connexion autorisée. Tester au moins deux appareils physiques, en Wi-Fi puis 4G/5G, avec rotation, verrouillage, retour au premier plan, H.264 et H.265 si disponible. Mesurer le délai entre accord et première image effectivement affichée. Vérifier la révocation et l’isolation des organisations.

Pour Google Play, envisager ensuite une [Trusted Web Activity](https://developer.chrome.com/docs/android/trusted-web-activity/overview) signée. Chaque origine doit prouver son association avec l’application via Digital Asset Links. La PWA reste plus simple à distribuer sur des domaines clients indépendants. Le dépôt TailRemote 2.4.0 examiné ne contient aucun projet Android Gradle réutilisable.
