# Historique des clients WeRemote

Les numéros Windows correspondent aux versions du MSI. Les versions Android suivent le numéro de l’APK.

## windows-v2.6.75

- Intégration de [TailRemote 2.6.2](https://github.com/LewisOrton/tailremote/releases/tag/v2.6.2). Sur les postes NVIDIA, le client dispose d’une seconde méthode pour activer l’encodeur matériel H.264 ou H.265. Sur AMD, il adapte le débit pour réduire le trafic quand le bureau est immobile.
- La capture audio Windows démarre de manière asynchrone et reste soumise à l’autorisation du poste.
- Retrouvez **Affichage → Qualité vidéo** pour changer de profil sans vous reconnecter avec la console à jour. Le MSI et l’EXE conservent l’inscription du poste.

## windows-v2.6.72

- Pendant une prise en main Windows, ouvrez **Affichage → Qualité vidéo** pour passer entre **Automatique**, **Définition native** et **Économique** sans vous reconnecter.
- Le lecteur conserve l’écran sélectionné, l’échelle et le mode TailVision. Il affiche la définition reçue et signale si le poste ne confirme pas le changement.
- Mettez à jour la console et le client Windows. L’EXE et le MSI conservent l’inscription du poste. Avec un ancien client, le choix s’applique à la prochaine connexion.

## windows-v2.6.66

- Les sessions par mot de passe peuvent partager le son du PC et le presse-papiers texte. Quand le poste indique **Prêt**, cocher les options souhaitées sur le PC avant de se connecter. Dans le lecteur, cliquer sur **Son** pour écouter le PC.
- Les deux choix sont désactivés par défaut et conservés dans le profil Windows jusqu’au remplacement ou à la suppression du mot de passe. Les sessions par code gardent leurs propres autorisations.
- Le service de déverrouillage ne partage ni le son ni le presse-papiers. Les options s’appliquent au bureau une fois la session Windows déverrouillée.
- L’EXE portable et le MSI conservent l’inscription du poste. La console existante prend déjà en charge les deux fonctions.

## android-v0.10.1

- L’application communique sa version à l’annuaire lors de l’inscription et à chaque signal de présence. La nouvelle colonne **Version** du parc indique si une mise à jour est disponible.
- La mise à jour de la version signée conserve l’inscription et ne demande aucune autorisation Android supplémentaire.

## windows-v2.6.63

- La fenêtre Windows affiche en permanence **v2.6.63** en bas à gauche. Ce numéro correspond à celui du client WeRemote dans la console, du MSI et des propriétés de l’EXE.
- Le client ne recherche plus les mises à jour de TailRemote. La flèche bleue disparaît. La console continue de distribuer les versions WeRemote dans **Déploiement → Windows**.
- Le moteur reste TailRemote 2.6.1 avec TailVision. Aucune nouvelle inscription du poste n’est nécessaire.

## windows-v2.6.57

- Passage à [TailRemote 2.6.1](https://github.com/LewisOrton/tailremote/releases/tag/v2.6.1). La capture gère la rotation des écrans DXGI et dispose d’une solution de repli avec Windows Graphics Capture sous Windows 10.
- Dans la console mise à jour, **Affichage → TailVision** permet de comparer **Standard** et **Économie de données** pendant une session. Le second mode adapte le plafond vidéo à la définition et à la cadence, dans la limite de 3 Mbit/s. [Guide d’essai](https://github.com/weaccess/weremote/blob/windows-v2.6.57/docs/tailremote-2.6.1.md).
- Les réglages NVIDIA NVENC s’appliquent sur les cartes compatibles. La priorité H.265 et le repli H.264 sont conservés.
- L’EXE portable et le MSI restent compatibles avec l’annuaire WeRemote. Le MSI conserve le service de déverrouillage et l’inscription du poste.

## windows-v2.5.49

- Passage à [TailRemote 2.5.1](https://github.com/LewisOrton/tailremote/releases/tag/v2.5.1), incluant les changements de la version 2.5.0. Le client conserve la priorité H.265 et le repli H.264. La correction Intel QSV évite un passage inutile à l’encodage logiciel H.264 sur les machines concernées.
- La capture audio Windows utilise une horloge plus régulière. Les temporisateurs et le transport des commandes bénéficient des améliorations de latence de TailRemote.
- Les deux sockets UDP qui relient le moteur vidéo au relais local sont limitées à la boucle locale. Le partage reste réservé à l’annuaire WeRemote.
- Le MSI conserve le service, les raccourcis et les réglages du poste. La mise à niveau ne demande aucune nouvelle inscription.

## windows-v2.4.45

- WeRemote retrouve à la réouverture le dernier état de l’interrupteur, y compris en mode avec accord local. Si aucun choix n’était enregistré, activer la disponibilité une première fois. Les demandes par code nécessitent toujours votre accord.
- Si le réseau tarde au démarrage, le client réessaie automatiquement. Un arrêt volontaire reste mémorisé.
- Le client portable et celui du MSI s’appellent désormais `WeRemote.exe`. Après une mise à niveau du MSI, ouvrir une fois le raccourci WeRemote avec le même profil Windows pour reprendre le lancement automatique s’il était activé.

## windows-v2.4.41

- Les nouvelles inscriptions Windows et le service de déverrouillage utilisent une identité sans échéance programmée. Mettre à jour le contrôleur pour lever la limite annuelle de l’annuaire.
- Le retour après une longue période hors ligne conserve la fiche du poste. La révocation reste disponible dans la console.

## windows-v2.4.39

- Le bouton de disponibilité WeRemote reste bleu et utilisable pendant les vérifications périodiques de l’annuaire. Lorsque rien ne change, le client évite de redessiner le panneau.
- Désactiver la disponibilité pendant une vérification coupe immédiatement la prise en main à distance. Le client ignore toute nouvelle demande dans la réponse en cours, puis signale son arrêt à l’annuaire.

## windows-v2.4.37

- L’adresse HTTPS du serveur est fournie par le code d’invitation WR2. Le champ reste en lecture seule, y compris pour un déploiement sur site.
- Le panneau indique l’adresse du technicien lors de la demande et pendant le partage du bureau.
- Le même poste conserve sa fiche au passage de l’écran verrouillé au bureau. Le déverrouillage à distance nécessite le service fourni par le MSI et son activation locale.
- Le MSI ajoute les raccourcis du bureau et du menu Démarrer. Le client portable reste disponible pour une utilisation sans installation.

## android-v0.10.0

- Sur le téléphone, choisissez de parler avec le technicien pendant le partage. Dans la console, cliquez sur **Rejoindre l’appel**. Les deux participants peuvent couper leur micro ou raccrocher sans interrompre l’image.
- Le pointeur reste disponible. Seul le client manipule le téléphone. L’application ne déclare plus de service d’accessibilité et ne demande plus d’exemption directe de batterie.
- Mettre à jour la console et le synchroniseur avant l’APK. Le partage vidéo reste disponible sans micro. L’appel nécessite un accès au relais TURN/TLS sur TCP 443 depuis les deux appareils.

## android-v0.9.1

- Les nouveaux téléphones inscrits reçoivent une identité sans échéance programmée. Mettre à jour le contrôleur pour lever la limite annuelle de l’annuaire.
- La mise à jour conserve la clé du téléphone. Le consentement au partage et la révocation restent inchangés.

## android-v0.9.0

- Sur le cloud, les téléphones compatibles peuvent recevoir une demande d’assistance via Firebase lorsque cette option est configurée.
- Les installations sur site et les appareils sans services Google continuent à recevoir les demandes par HTTPS.
- La présence dans le parc repose sur les échanges avec le téléphone. La livraison d’une notification ne suffit pas à le déclarer en ligne.

## android-v0.8.5

- La visionneuse de la console exploite mieux les petits écrans pendant une assistance Android.
- La fin de l’assistance ramène au parc. Le suivi de présence en veille a été amélioré.
- Pour les changements de la visionneuse et du retour au parc, mettre aussi à jour le contrôleur.

## android-v0.8.4

- Le scan du QR d’inscription présente l’organisation et les informations de comparaison avant validation.
- Le réglage de batterie peut être demandé directement pour WeRemote sur les appareils compatibles.

## android-v0.8.3

- Une aide au réglage de la batterie permet de réduire les interruptions des demandes d’assistance lorsque le téléphone est en veille.

## android-v0.8.2

- Le propriétaire du téléphone peut choisir de réactiver la réception des demandes après un redémarrage. Le partage d’écran nécessite toujours son accord.

## android-v0.8.1

- Le scan du QR devient le premier choix pour inscrire un appareil. La saisie du serveur et du code reste disponible si la caméra ne peut pas être utilisée.

## android-v0.8.0

- Le QR d’inscription indique le serveur de destination. Le même APK peut être utilisé pour le cloud et les installations sur site.

## android-v0.7.0

- Première diffusion de l’APK signé sur GitHub avec son empreinte SHA-256.
- L’application identifie le technicien avant et pendant l’assistance. Le mode invité a été retiré.
