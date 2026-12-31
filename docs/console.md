# Console WeRemote

Le [pilote HTTPS sur une IP](port-partage.md) remplace l’adresse locale et les tunnels SSH par `https://remote.weaccess.pro`.

Après la [mise à jour du contrôleur et du tunnel SSH](controle.md), ouvrir la console locale sur http://localhost:28788/ et [créer son compte ou se connecter](comptes.md). Chaque adresse e-mail vérifiée appartient à une seule organisation. Le propriétaire gère les accès depuis **Administration → Paramètres → Utilisateurs**. Le navigateur conserve le thème et un cookie de session valable quatre heures. Les fiches et les favoris sont partagés entre les administrateurs de la même organisation.

La [formule gratuite](licences.md) est limitée au propriétaire, à 10 appareils enregistrés et à une intervention simultanée. Les administrateurs voient les compteurs d’utilisateurs et d’appareils dans **Paramètres → Licences**. Le plafond d’appareils apparaît aussi dans **Ajouter un poste**. Une licence peut fixer chaque plafond indépendamment. Une invitation en attente ne réserve aucune place. Le propriétaire désigné par l’exploitant peut aussi [inviter une organisation indépendante](exploitation.md) depuis ce même onglet.

Dans la barre du haut, le soleil active le mode clair et la lune le mode sombre. Le globe permet de choisir **Français**, **English** ou **Langue du navigateur**. Ce choix est aussi disponible dès la connexion. Il s’applique immédiatement et reste mémorisé dans ce navigateur pour cette console.

Dans **Administration → Paramètres → Accès réseau**, le propriétaire ou un administrateur peut [limiter la console à des adresses et plages IPv4 ou IPv6](comptes.md#accès-réseau-par-organisation). Ce réglage s’applique à tous les membres de son organisation.

## Parc

- Dans **Sites et groupes** ou **Modifier la fiche**, choisir un poste et renseigner son alias, son site et son groupe. Reprendre une valeur proposée pour réutiliser un site. Effacer le champ pour retirer l’affectation. Le nom Windows et l’identifiant d’inscription restent inchangés.
- L’étoile ajoute ou retire un favori. La recherche porte sur le nom Windows, l’alias, le site, le groupe et l’identifiant. La touche `/` place le curseur dans la recherche. Cliquer sur **Poste** pour inverser le tri.
- **En ligne** indique une présence récente. **Se connecter** demande le partage du bureau quand le poste le propose. Si un mot de passe permanent est activé, la fiche offre aussi **Mot de passe**. Un **Test d’accord** n’ouvre aucune vidéo.
- **Sessions actives** liste les demandes et accords en cours. **Historique** montre les 100 dernières ouvertures du relais pour l’organisation, ou pour le poste depuis **Dernières interventions**. Chaque ligne commence à l’ouverture du relais, avant la première image. Une interruption brutale du contrôleur peut laisser une fin inconnue. Cet historique débute avec cette version. Les heures de début et de fin sont conservées en base sans purge automatique. Aucun contenu du bureau ni du presse-papiers n’est archivé.
- Chaque nouvelle intervention indique l’identifiant du compte utilisé. Les anciennes lignes restent sans identifiant. Ouvrir une intervention par onglet. **Administration → Paramètres → [Licences](licences.md)** indique les places utilisées par le compte et l’organisation.

### Actualisation du parc

Lorsqu’un poste Windows ou un téléphone Android signale sa présence, le parc se met à jour sans intervention. Une inscription seule ne suffit pas à afficher **En ligne**. La console suit aussi les changements de disponibilité, le verrouillage, les interventions, les déplacements entre sites ou groupes et les révocations. Plusieurs changements rapprochés sont regroupés.

**Dernière présence** indique le dernier signal reçu par l’annuaire. Cette date reste visible après la déconnexion. **Jamais** signifie qu’aucun signal n’est enregistré. Si une ancienne version du contrôleur a effacé la date, le prochain signal la rétablira.

Au-delà de 90 jours complets sans signal, une horloge orange indique le nombre de jours écoulés à côté de **Hors ligne**. La fiche conserve la date et l’heure du dernier signal. Dans **Filtres**, cocher **Sans contact depuis plus de 90 jours** pour isoler ces appareils. Le calcul utilise l’heure du serveur et ignore les fiches sans date connue, révoquées ou déjà expirées. Au prochain signal, le marqueur disparaît et le poste quitte la liste filtrée. L’inactivité seule ne coupe aucun accès et ne libère aucune place de licence.

Une déconnexion annoncée par le client Windows est visible dès sa prise en compte. En cas de coupure brutale, la présence expire après 45 secondes sous Windows. Sur Android, le délai habituel est de 20 secondes. Une vérification toutes les 10 secondes au repos détecte ces expirations et sert de secours si le navigateur perd le canal de notification. La console se reconnecte automatiquement et relit le parc.

Chaque onglet connecté utilise le WebSocket `/inventory/watch` sur l’origine de la console, avec WSS sur HTTPS. Le navigateur reçoit uniquement le signal `refresh`. Le serveur filtre les notifications selon l’organisation, le site et le groupe autorisés, puis contrôle de nouveau les droits lors de la lecture du parc. Il vérifie aussi la session et les restrictions IP avant chaque signal et toutes les 20 secondes au repos.

Le contrôleur accepte jusqu’à 8 abonnements par utilisateur, 64 par organisation et 256 au total. Ces limites ne consomment aucune place d’intervention. Au-delà, la vérification périodique continue de fonctionner. Le déploiement Compose habituel ne nécessite aucun paramètre supplémentaire. Pour une base externe, réserver une connexion PostgreSQL supplémentaire par contrôleur avec prise en charge de `LISTEN/NOTIFY` en mode session.

## Version des clients

Dans **Tous les postes**, la colonne **Version** compare la dernière version connue à celle disponible dans **Déploiement**. Sélectionner **Filtres → Mises à jour → À mettre à jour** pour préparer les [mises à jour du parc](mises-a-jour.md). La version d’un ancien APK ou d’un client Windows non reconnu reste inconnue.

## Identité des appareils

Mettre à jour le contrôleur avec `./directory.sh start` hors intervention. Au démarrage, chaque inscription Windows ou Android encore valide devient permanente. Le poste conserve son identifiant, sa clé, son rattachement et son historique. Il peut revenir après plusieurs mois hors ligne. Une fiche révoquée ou déjà expirée reste désactivée. L’onglet **Expirés** apparaît uniquement pour ces anciennes expirations.

Les nouveaux clients Windows et Android utilisent la date X.509 conventionnelle de fin indéfinie, le 31 décembre 9999 à 23 h 59 min 59 s UTC ([RFC 5280, section 4.1.2.5](https://www.rfc-editor.org/rfc/rfc5280#section-4.1.2.5)). La même règle vaut pour la nouvelle identité du service de déverrouillage Windows. Les anciens certificats conservent leurs dates d’origine. Pour reconnaître un ancien appareil après cette date, le contrôleur exige la preuve de possession de sa clé par TLS et l’empreinte exacte déjà liée à une inscription permanente non révoquée. Un certificat déjà expiré ne permet aucune nouvelle inscription. Si le système local ne présente plus son ancien certificat, réinscrire l’appareil avec un client à jour.

Les certificats HTTPS du serveur, la signature des logiciels, les invitations, les comptes et les sessions conservent leurs propres règles. En cas de perte, de cession ou de compromission d’un appareil, le révoquer sans attendre. Une clé compromise ne perd plus automatiquement sa validité au bout d’un an.

## Révoquer et supprimer un poste

**Révoquer le poste** interrompt son accès et conserve sa fiche. Depuis **Révoqués**, sélectionner la fiche révoquée, choisir **Supprimer définitivement** et confirmer pour effacer aussi ses interventions. L’action est irréversible et réservée aux administrateurs de l’organisation. Le journal de sécurité enregistre l’auteur et la date de la suppression, sans les données de la fiche.

Pour [réinscrire un PC Windows](windows-service.md#rouvrir-le-client-ou-réinscrire-un-poste-révoqué), réinitialiser son inscription dans l’application et utiliser une nouvelle invitation. La suppression de la fiche côté serveur reste facultative.

## Ajouter un poste

1. Vérifier l’organisation affichée puis choisir **Ajouter un poste**. Renseigner les champs facultatifs **Alias**, **Site** et **Groupe**. Le filtre de site préremplit le site. Les suggestions de groupe suivent le site saisi. Changer de site efface le groupe pour éviter une affectation involontaire. Les nouveaux noms sont acceptés.
2. Cliquer sur **Générer le code** et vérifier le récapitulatif. Sur le port HTTPS partagé, [le QR Android et le code Windows](port-partage.md#clients-communs-au-cloud-et-aux-installations-sur-site) indiquent le serveur à utiliser. Sous Windows, coller l’invitation WR2 dans le client à jour et vérifier le champ **Serveur HTTPS** en lecture seule. Transmettre uniquement par un canal de confiance. Le code est valable dix minutes au maximum.
3. [Inscrire le poste](consentement.md). Le contrôleur applique les valeurs de l’invitation dès la première inscription réussie. Le nom Windows reste visible. Une invitation inutilisée ne crée aucune fiche.

Les techniciens voient uniquement les postes de leur site et, le cas échéant, de leur groupe. Un poste sans site reste réservé aux administrateurs de son organisation. Vérifier l’orthographe des nouveaux noms avant d’envoyer le code.

## Déploiement

Ouvrir **Administration → Déploiement** avec un compte propriétaire ou administrateur.

- **Windows** s’ouvre par défaut. Choisir le MSI avec service ou l’EXE portable. Déplier **Empreintes et mise à jour** pour vérifier les fichiers. Cliquer sur **Inscrire un poste** pour ouvrir le formulaire avec Windows présélectionné.
- **Android** apparaît si le [port HTTPS partagé](port-partage.md) est configuré. [Scanner le QR code de téléchargement](android.md#installer-lapplication-par-qr-code) avec l’appareil photo du téléphone. Après installation, choisir **Inscrire un téléphone** pour ajouter une fiche par QR code ou code d’inscription, ou **Assistance ponctuelle** pour [dépanner sans inscription](android.md#assistance-ponctuelle-sans-inscription) avec un code à neuf chiffres.

Les deux boutons d’inscription ouvrent le formulaire **Ajouter un poste** avec les mêmes champs facultatifs. Les appareils déjà inscrits restent accessibles depuis le parc.

## Exécutable Windows

L’onglet **Windows** propose [WeRemote-x64.msi avec service Windows](windows-service.md). Cette version pilote permet de tester l’accès à une session verrouillée après activation locale sur la fiche existante. Après déverrouillage, le lecteur reprend automatiquement le bureau du même utilisateur. Le lecteur indique le délai de première image dans les statistiques de connexion.

**Déploiement → Windows** et **Ajouter un poste** permettent de récupérer le même exécutable autonome Windows x64, compilé depuis la branche `weremote`. Il ne contient aucun secret d’inscription. La console affiche et vérifie son SHA-256 avant téléchargement. Ce pilote n’est pas signé Authenticode. Vérifier la provenance du fichier avant de l’exécuter et respecter les politiques de sécurité du poste.

Quitter les anciennes instances par le menu de chaque icône avant de lancer le nouveau fichier. Le bouton **×** masque la fenêtre pendant un partage. Le menu de l’icône unique permet de rouvrir le panneau, d’arrêter le partage ou de quitter. Une sortie complète met le poste hors ligne. À la réouverture, WeRemote reprend le dernier état de l’interrupteur, avec ou sans mot de passe permanent. Sur un ancien profil sans choix enregistré, activer la disponibilité une première fois. Le profil Windows conserve la clé d’inscription et l’identifiant du mot de passe autorisé. Le client ne démarre aucun service local Tailscale ou LAN/VPN.

**Lancer au démarrage** ouvre ce fichier à la prochaine ouverture de session de l’utilisateur. Placer l’exécutable dans un dossier stable avant de cocher la case. La décocher avant de déplacer le fichier. **Déverr. à distance** reste grisé dans le client portable, qui ne dispose pas du service Windows requis.

Voir le [suivi des versions et la mise à jour des postes](mises-a-jour.md).

## Mettre à jour le paquet embarqué

Après une compilation Windows réussie, télécharger l’artefact externe `tailremote-weremote-windows-x64-unsigned` du workflow GitHub Actions et relever son champ `digest` dans les métadonnées GitHub. Depuis la racine du dépôt, utiliser le ZIP externe contenant `build.json`.

```bash
python3 integrations/tailremote/package_console.py "$ARTIFACT_ZIP" "$ARTIFACT_DIGEST"
make test
```

Le script vérifie l’empreinte de l’artefact, la source, la révision épinglée, le ZIP interne et la licence. Versionner ensemble `WeRemote.exe`, `WeRemote-x64.msi`, `windows.json` et les notices dans `cmd/directory/web`. Le serveur intègre ces fichiers à la compilation pour les déploiements sur site sans accès à GitHub. Les deux paquets sont servis par la console authentifiée, jamais par le port public des agents.
