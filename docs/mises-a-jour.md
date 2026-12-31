# Mise à jour du client WeRemote

## Publication des clients sur GitHub

Le [suivi des versions stables de TailRemote](suivi-tailremote.md) automatise les tests des nouvelles versions et permet d’intégrer les correctifs compatibles.

Pour chaque version, ajouter au [journal des modifications](../CHANGELOG.md) une section `## android-vX.Y.Z` ou `## windows-vX.Y.N` décrivant les changements visibles par les utilisateurs. Sans section dédiée, la note reprend les douze derniers titres de commits du client concerné depuis sa dernière version. Les notes peuvent être corrigées dans GitHub sans remplacer les fichiers.

- Android conserve la [publication signée](signature-android.md). Seuls les APK stables entrent dans le circuit de mise à jour de la console.
- Windows utilise le numéro du MSI. La compilation seule ne déclenche pas la publication. Importer l’artefact avec `integrations/tailremote/package_console.py` et intégrer les fichiers et le manifeste dans `main` pendant les sept jours de conservation de l’artefact. Le workflow **Publish Windows preview** peut aussi être lancé manuellement depuis `main`.
- Avant publication, le workflow vérifie l’exécution Windows, l’archive de compilation, la révision des sources, les empreintes et l’identité des deux fichiers de la console. Une différence bloque la publication. Un numéro déjà publié ne peut pas être remplacé.
- Le tag `windows-vX.Y.N` reste en préversion. Les fichiers `WeRemote.exe` et `WeRemote-x64.msi` ne sont pas signés. L’empreinte SHA-256 permet de comparer un téléchargement, sans certifier l’identité de l’éditeur. Le générateur de licences n’est pas publié avec les clients.

À partir du MSI 2.4.45, le client installé et le fichier fourni par la console à jour se nomment `WeRemote.exe`. Sur GitHub, `TailRemote.exe` et `SHA256SUMS` restent disponibles pour les anciens synchroniseurs. Les deux EXE ont le même contenu. Une ancienne console conserve le nom de téléchargement historique jusqu’au prochain déploiement. Le MSI installe toujours le nouveau nom.

## Synchronisation des clients

Un seul service Compose `sync` récupère les clients activés. Chaque plateforme conserve ses vérifications et son volume. Les téléchargements Android et Windows sont contrôlés indépendamment toutes les 15 minutes. Un échec entraîne une nouvelle tentative après deux minutes sur la seule plateforme concernée. La console recharge les fichiers sans interrompre les sessions. Aucune application n’est installée automatiquement sur les appareils.

### Migration depuis les deux services

Effectuer cette mise à jour une fois, hors intervention. Si les deux plateformes sont déjà activées dans `.env.directory`, les commandes suivantes suffisent.

```bash
cd /srv/weremote
git pull --ff-only
./directory.sh start
./directory.sh sync-status
```

Le script construit d’abord la nouvelle image, puis retire uniquement les anciens conteneurs `android-sync` et `windows-sync` du projet. Les volumes `android-publications` et `windows-publications`, l’empreinte publique Android et les réglages Windows sont réutilisés. Ne pas supprimer les volumes. Le service ne reçoit ni les clés privées ni les identifiants de la base ou du serveur SMTP.

Si une seule plateforme était activée, elle reste la seule synchronisée. Pour ajouter l’autre, utiliser [la procédure Android](signature-android.md) ou la commande Windows ci-dessous. Sans activation, aucun synchroniseur ne tourne. Avec Windows seul, l’image n’embarque pas Java ni les outils Android.

| Commande | Fonction |
| --- | --- |
| `./directory.sh sync-status` | État du service commun et derniers contrôles |
| `./directory.sh android-status` | Journaux Android uniquement |
| `./directory.sh windows-status` | Journaux Windows uniquement |

## Synchronisation Windows sur le VPS

Par défaut, la console sert la version intégrée à son image. Pour recevoir les **préversions Windows non signées** publiées par WeAccess, exécuter une fois ces commandes hors intervention. La première activation reconstruit la console et peut interrompre les sessions en cours.

```bash
cd /srv/weremote
git pull --ff-only
./directory.sh windows-enable
./directory.sh windows-status
```

Le premier contrôle précède l’ajout de `DIRECTORY_WINDOWS_AUTO=preview` à `.env.directory`. En cas d’échec avant activation, vérifier la sortie de la commande et réessayer. Les démarrages suivants utilisent `./directory.sh start`. Aucun jeton GitHub, port entrant ou paramètre Android n’est nécessaire.

Le service isolé `sync` vérifie toutes les 15 minutes le [manifeste de la branche protégée main](https://github.com/weaccess/weremote/blob/main/cmd/directory/web/windows.json). Il récupère les deux fichiers de la publication `windows-v<packageVersion>` et compare leurs empreintes au manifeste et à `WeRemote-SHA256SUMS`. La révision incluse dans l’EXE et le numéro du MSI sont également contrôlés. Une version antérieure ou un changement de fichiers sous le même numéro est refusé. Cette vérification repose sur la sécurité du dépôt GitHub et de HTTPS. Elle ne fournit pas de signature Authenticode.

Autoriser les sorties HTTPS vers `raw.githubusercontent.com`, `github.com`, `release-assets.githubusercontent.com` et `objects.githubusercontent.com`. Le service ne reçoit aucun secret de la console. L’EXE et le MSI sont publiés ensemble dans un volume persistant, monté en lecture seule par le contrôleur. La console les recharge sous 15 secondes, sans redémarrage. Vérifier la version dans **Déploiement → Windows**. Les postes déjà installés restent inchangés.

Si une publication manque, si GitHub est indisponible ou si un contrôle échoue, la dernière paire validée reste disponible. Le service réessaie après deux minutes. En l’absence de cache valide au démarrage, la console utilise la paire intégrée à son image. Pour revenir aux fichiers intégrés, exécuter `./directory.sh windows-disable` hors intervention. Cette commande redéploie le contrôleur, conserve le volume et laisse la synchronisation Android activée si elle était configurée. Elle peut rétablir une version plus ancienne dans les téléchargements.

## Pilote actuel

Dans **Déploiement → Windows**, relever le numéro du paquet WeRemote, la version de TailRemote et les huit premiers caractères de la révision. Deux versions de WeRemote peuvent avoir la même version de TailRemote.

Depuis la version 2.6.63, le client Windows affiche en bas à gauche son numéro WeRemote, également présent dans les propriétés du fichier et dans le MSI. Ce numéro identifie la version en cours d’exécution. La console affiche la version disponible au téléchargement. Le client ne consulte plus le service de mise à jour TailRemote. Le suivi du projet sur GitHub et la synchronisation du serveur WeRemote restent indépendants.

La colonne **Version** indique la dernière version connue, même hors ligne. **Filtres → Mises à jour → À mettre à jour** regroupe les postes Windows et Android pour lesquels la console propose une version plus récente. La recherche accepte un numéro de version. La fiche du poste indique la version disponible en cas d’écart. Aucune mise à jour ne démarre depuis cette colonne.

- **Windows** — L’annuaire associe la révision Git complète aux numéros des paquets publiés. Il conserve cette correspondance en base lors de chaque synchronisation validée. Une révision manquante, inconnue ou commune à plusieurs versions donne « Inconnue ».
- **Android** — À partir de l’APK 0.10.1, l’annuaire compare les codes de version Android au sein du même paquet. Une version pilote et une version de diffusion ont des identifiants distincts. Dans ce cas, seul le numéro est affiché.
- **Plus récente** signifie que le poste possède une version plus récente que le téléchargement proposé par cette console. Conserver la version du poste. Les fiches révoquées ou expirées ne font l’objet d’aucune recommandation.

Pour le diagnostic Windows, ouvrir **Filtres → Client Windows** ou consulter la fiche du poste. La comparaison porte sur la révision complète du dernier client qui a contacté le contrôleur.

| État | Interprétation |
| --- | --- |
| Même révision | Le poste annonce la révision du paquet proposé. |
| Révision différente | Vérifier le paquet utilisé avant de le remplacer. La révision seule ne donne pas l’ordre des versions. |
| Révision inconnue | Le client ne communique pas encore sa révision. C’est notamment le cas des anciens clients. |

Cette déclaration est informative. Elle ne prouve ni l’intégrité du fichier lancé ni l’identité du poste. Les droits restent liés au certificat du poste et au compte de l’opérateur.

### Remplacer le client portable

1. Depuis le poste Windows, télécharger **WeRemote.exe** dans **Déploiement → Windows**. La console vérifie le SHA-256 du téléchargement. Pour un transfert séparé, comparer aussi le résultat de `Get-FileHash .\WeRemote.exe -Algorithm SHA256` à l’empreinte affichée sous **Empreintes et mise à jour**. Le pilote reste non signé.
2. Prévoir un accès local. Terminer l’intervention et quitter WeRemote par son icône de notification. Fermer la fenêtre seule peut laisser le programme actif.
3. Conserver une copie de la version précédente. Quitter le client portable avant de remplacer le fichier. Si son nom change, décocher **Lancer au démarrage** sur l’ancienne copie avant de quitter, puis recocher la case sur la nouvelle si souhaité. Utiliser le même profil Windows pour conserver le certificat et l’autorisation par mot de passe.
4. Si nécessaire, réactiver la disponibilité. Vérifier la révision dans la fiche après la prochaine présence. Si le nouveau client ne se connecte pas, le quitter et remettre la copie précédente.

### Installer le MSI et préparer la signature

Le [pilote du service](windows-service.md) se met à jour manuellement. Le flux Windows construit le MSI x64 avec WiX 4.0.6 et un numéro `X.Y.N`. X et Y sont lus dans la version du client compilé et N est le numéro d’exécution du workflow. Le même identifiant de mise à niveau relie les paquets. Windows Installer refuse les versions inférieures. Ne jamais republier un numéro existant avec un contenu différent.

Pour une diffusion publique, demander un certificat **Code Signing** au nom légal de l’entreprise auprès d’une autorité de confiance Windows. Le fournisseur valide l’entreprise. Choisir un token matériel ou un service de signature avec HSM et fournisseur de clés compatible avec SignTool et le magasin Windows. Un certificat HTTPS du domaine ne convient pas. Un certificat autosigné ne sera reconnu que sur des postes configurés pour lui faire confiance.

Sur un poste de signature Windows isolé, installer les outils de signature du SDK Windows, WiX 4.0.6 et le logiciel du fournisseur. Conserver la clé privée dans le token ou le service de signature. Le VPS et le dépôt ne doivent recevoir ni la clé ni son code PIN. Si le service fournit uniquement une intégration de signature distante avec une DLL dédiée, utiliser sa procédure dans la fonction `Set-ReleaseSignature` à la place du sélecteur d’empreinte.

Ouvrir PowerShell à la racine d’une copie vérifiée de WeRemote. Utiliser une nouvelle compilation dont le numéro n’a jamais été distribué. Importer l’artefact vérifié avec `package_console.py` dans cette copie de travail avant la signature. Le numéro du MSI doit correspondre à celui déjà intégré dans l’EXE.

```powershell
Get-Command signtool.exe, wix.exe
Get-ChildItem Cert:\CurrentUser\My -CodeSigningCert |
    Where-Object { $_.HasPrivateKey -and $_.NotAfter -gt (Get-Date) } |
    Format-Table Subject, Thumbprint, NotAfter

$empreinteCertificat = (Read-Host 'Empreinte du certificat choisi').Replace(' ', '')
$web = '.\cmd\directory\web'
$manifest = Get-Content "$web\windows.json" -Raw | ConvertFrom-Json
$numeroPublication = ([version]$manifest.packageVersion).Build
if ((Get-FileHash "$web\WeRemote.exe" -Algorithm SHA256).Hash -ne $manifest.sha256) {
    throw 'Empreinte du client incorrecte'
}
$sortie = New-Item -ItemType Directory -Path ".\release-$numeroPublication" -ErrorAction Stop
Copy-Item "$web\WeRemote.exe" -Destination $sortie.FullName
.\integrations\tailremote\installer.ps1 -Client "$sortie\WeRemote.exe" -OutputDirectory $sortie.FullName -Build $numeroPublication -SignThumbprint $empreinteCertificat
Get-ChildItem $sortie.FullName -File -Include *.exe,*.msi -Recurse |
    Get-AuthenticodeSignature | Format-Table Path, Status, SignerCertificate, TimeStamperCertificate
```

Le [script de signature](../integrations/tailremote/installer.ps1) signe et horodate l’EXE avant de construire le MSI, puis signe et vérifie aussi le MSI et contrôle les deux identités de signature. Tout échec interrompt le processus. Le job du pilote ne possède aucune clé de signature. Il installe et désinstalle le MSI non signé sur un runner Windows jetable. Le paramètre `-TestInstallation` est réservé à cet environnement.

La signature produit deux fichiers dans le dossier `release-<numéro>`. Vérifier leurs signatures sur une seconde machine Windows propre. Le script ne les publie pas dans la console.

Pour préparer la diffusion, intégrer ensemble l’EXE et le MSI signés dans `cmd/directory/web`. Actualiser les champs `sha256` et `installerSha256` de `windows.json` avec les empreintes des fichiers **après** signature. Si vous distribuez une archive, la reconstruire avec les fichiers signés et renseigner son empreinte dans `artifact`. Conserver la révision des sources. Le script d’import actuel importe le pilote non signé et écraserait ces fichiers. Avant publication, adapter la mention « Pilote non signé » dans les deux langues, lancer `go test ./cmd/directory -run TestWindowsDistribution`, reconstruire le contrôleur et revérifier les deux téléchargements. Tester aussi le refus d’un certificat révoqué, d’un paquet altéré et du retour à une ancienne version.

Le sélecteur `/sha1` identifie le certificat par son empreinte. Les empreintes de fichier et d’horodatage sont calculées en SHA-256. Vérifier que les deux signatures sont valides et horodatées et que l’éditeur correspond à l’entreprise. La signature ne garantit pas l’absence d’avertissement SmartScreen. Voir [SignTool](https://learn.microsoft.com/windows/win32/seccrypto/signtool) et [Get-AuthenticodeSignature](https://learn.microsoft.com/powershell/module/microsoft.powershell.security/get-authenticodesignature).

## Déploiement automatique envisagé

Aucune installation automatique n’est activée. La signature seule ne suffira pas. Il reste à réaliser les étapes suivantes.

- **Publication** — produire des paquets WeRemote signés Authenticode. Publier un manifeste signé avec un numéro de version croissant propre à WeRemote, le canal, la plateforme, la version minimale du contrôleur, l’empreinte du paquet et une date d’expiration. Séparer la clé de signature du contrôleur Web et prévoir sa rotation.
- **Distribution** — le client interroge son annuaire en HTTPS avec son certificat. Le contrôleur sur site peut importer les mêmes paquets hors ligne. Le client vérifie la signature avec une clé de confiance embarquée, l’éditeur, la version et l’empreinte. Refuser les versions anciennes, les manifestes expirés et les paquets modifiés. Le contrôleur ne peut pas fournir de commande arbitraire.
- **Pilotage** — autorisation explicite par organisation, choix d’un site ou d’un groupe pilote, puis déploiement par vagues avec pause et journal d’audit. Un technicien ne peut pas publier une version. Tester sur quelques postes avant d’étendre au parc.
- **Installation** — différer tant qu’une session ou une demande est active. Conserver la configuration et le certificat, vérifier le retour de la présence et restaurer le paquet local précédent en cas d’échec. Remonter le résultat au contrôleur. Tester aussi les interruptions réseau et les redémarrages en cours de mise à jour.
