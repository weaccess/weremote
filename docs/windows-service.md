# Pilote Windows x64 avec service

Le MSI installe le même client que le téléchargement portable sous `%ProgramFiles%\WeRemote`, des raccourcis **WeRemote** sur le bureau et dans le menu Démarrer et le service **WeRemoteLock**. Le service démarre avec Windows, avec l’accès désactivé. L’activation est réservée à l’administrateur local. Le pilote vise une session utilisateur déjà ouverte sur la console physique et verrouillée avec **Windows + L**.

Une seule inscription et un seul mot de passe permanent WeRemote suffisent. Le panneau utilisateur garde son certificat et associe la clé locale du service à sa fiche. Le service fonctionne sous LocalSystem pour l’écran verrouillé. Le partage du bureau reprend dans le panneau utilisateur avec ses droits habituels. Le son et le presse-papiers restent désactivés sur l’écran verrouillé. Après le déverrouillage, le bureau reprend les [autorisations locales du mot de passe](controle.md#autoriser-laccès-par-mot-de-passe).

### Migration du premier pilote

Mettre à jour le contrôleur, puis le client MSI. Les postes déjà inscrits conservent leur fiche ordinaire et leurs affectations. L’ancienne invitation spéciale et les identités dédiées au verrouillage sont hors service. Ces anciennes fiches sont exclues de la liste sans effacer leur historique ni fusionner des postes sur leur nom Windows. Une ancienne inscription de service seule ne suffit pas pour autoriser le bureau. Inscrire le profil utilisateur dans ce cas.

Le [manifeste Windows](../cmd/directory/web/windows.json) précise la version TailRemote, la révision exacte de WeRemote, le numéro du MSI et les empreintes des fichiers intégrés. Les [préversions GitHub](https://github.com/weaccess/weremote/releases) peuvent être plus récentes sur une console synchronisée.

### Vérifier les fichiers téléchargés

[Microsoft Defender SmartScreen](https://learn.microsoft.com/fr-fr/windows/security/operating-system-security/virus-and-threat-protection/microsoft-defender-smartscreen/) évalue les fichiers téléchargés, y compris les programmes d’installation. L’EXE et le MSI peuvent déclencher des avertissements différents. Une installation sans avertissement ne garantit ni la signature ni la sécurité du fichier. Garder les protections Windows actives.

Dans le dossier de téléchargement, vérifier la signature et comparer les empreintes avec celles de la console ou du fichier `WeRemote-SHA256SUMS` de la publication correspondante.

```powershell
Get-AuthenticodeSignature -FilePath .\WeRemote.exe, .\WeRemote-x64.msi | Select-Object Path, Status
Get-FileHash -Path .\WeRemote.exe, .\WeRemote-x64.msi -Algorithm SHA256
```

## Essai sur WIN10-TEST

1. Prévoir un accès physique et un compte Windows de test. Utiliser un poste isolé, à jour et autorisé à tester des logiciels non signés. Quitter la version portable par l’icône de notification après avoir décoché son lancement automatique. Conserver le fichier pour le retour arrière.
2. Dans **Déploiement → Windows**, télécharger **WeRemote-x64.msi** et déplier **Empreintes et mise à jour**. Comparer l’empreinte au manifeste de la révision approuvée depuis un canal de confiance. La comparaison intégrée au navigateur détecte une erreur de transfert. Elle ne garantit pas l’identité de l’éditeur.
3. Depuis PowerShell, dans le dossier du téléchargement, installer et contrôler le service.

```powershell
Get-FileHash .\WeRemote-x64.msi -Algorithm SHA256
Start-Process msiexec.exe -ArgumentList '/i "WeRemote-x64.msi" /norestart' -Wait
Get-Service WeRemoteLock
Get-ItemPropertyValue 'HKLM:\Software\WeRemote\Lock' Enabled
```

Le service doit être en cours d’exécution et la valeur doit être **0**. Si la politique Windows bloque l’installation, attendre une version signée. Conserver les protections du poste.

4. Ouvrir **WeRemote** depuis le bureau ou le menu Démarrer avec le même profil Windows. Si les raccourcis manquent, vérifier la version du MSI dans les applications installées. La version portable ne crée aucun raccourci. Avec le MSI, **Windows + R** puis `"%ProgramFiles%\WeRemote\WeRemote.exe" --weremote` ouvre aussi le client. Vérifier la fiche habituelle et réactiver le lancement à l’ouverture de session si souhaité.
5. Pour un PC neuf, utiliser **Ajouter un poste** une seule fois puis l’inscrire dans WeRemote. Pour un poste existant, réutiliser sa fiche. Partage arrêté, configurer le mot de passe permanent du poste si nécessaire. Choisir un secret distinct des identifiants Windows.
6. Cocher **Déverr. à distance**, valider l’élévation Windows et vérifier l’adresse du contrôleur avant de confirmer l’association. Activer la disponibilité WeRemote. Vérifier la mention **Déverrouillage activé** dans la fiche. Le panneau peut rester réduit dans la zone de notification. Une sortie complète ou le retrait de disponibilité interrompt l’accès.
7. Terminer tout partage et verrouiller le PC avec **Windows + L**. Depuis un autre appareil, ouvrir la console avec un [compte autorisé sur ce PC](comptes.md). Le propriétaire et les administrateurs ont accès à toute l’organisation. Pour un technicien, vérifier que le site du PC et, le cas échéant, son groupe correspondent à ses droits. Ouvrir la fiche **Écran verrouillé**, choisir **Mot de passe** et saisir le mot de passe permanent WeRemote du poste. Tant que la session Web est valide, la console ne redemande pas le second facteur pour cette opération.
8. Utiliser un compte Windows de test. Vérifier que Windows demande toujours ses propres identifiants. Le même lecteur doit afficher le bureau après une courte interruption, sans autre action dans la console, y compris en plein écran. Vérifier le bouton **Retirer** sur le PC et la présence d’une seule intervention dans l’historique.

## Disponibilité à la réouverture

Le MSI et le client portable mémorisent la position de l’interrupteur **WeRemote** pour le profil Windows et l’inscription en cours. Après la première inscription ou une mise à niveau sans choix enregistré, activer l’interrupteur une fois. Le mode avec accord local reste disponible sans mot de passe permanent.

- **Fermer** avec la croix garde le poste disponible dans la zone de notification.
- **Quitter** met le poste hors ligne. À la réouverture, WeRemote reprend le dernier choix. Si le réseau tarde, le client réessaie toutes les cinq secondes. **Prêt** confirme la réponse de l’annuaire.
- **Désactiver l’interrupteur** suspend la connexion, y compris au lancement suivant. Une réinitialisation ou un changement de mot de passe efface aussi le choix précédent.
- **Lancer au démarrage** reste facultatif et indépendant. Après la mise à niveau depuis un ancien MSI, ouvrir WeRemote une fois par le raccourci avec le même compte pour actualiser le chemin de lancement si cette option était cochée.

La reprise concerne la disponibilité du poste. Elle ne relance aucune session terminée. En mode assisté, chaque partage demande toujours un accord local et un nouveau code.

## Rouvrir le client ou réinscrire un poste révoqué

Pour rouvrir le panneau avec **Windows + R**, saisir `"%ProgramFiles%\WeRemote\WeRemote.exe" --weremote`. Le service Windows assure le déverrouillage. Le panneau s’ouvre dans la session de l’utilisateur.

Réinstaller le MSI conserve l’inscription du profil Windows. Après une révocation, utiliser le même compte Windows et procéder ainsi.

1. Terminer l’intervention et désactiver la disponibilité. Si le service est associé à ce profil, décocher **Déverr. à distance** et confirmer la désactivation avec les droits administrateur.
2. Cliquer sur **Réinitialiser…** et confirmer. Le client retire la clé locale, le certificat, l’autorisation liée au mot de passe permanent et la reprise automatique de disponibilité. Les autres profils Windows restent inchangés.
3. Dans la console, révoquer l’ancienne fiche si nécessaire. Sa suppression définitive est facultative.
4. Dans **Ajouter un poste**, générer une nouvelle invitation Windows. Coller le code WR2, vérifier le serveur affiché en lecture seule et inscrire le poste. Configurer à nouveau le mot de passe et le déverrouillage si souhaité.

### Conditions de reprise automatique

Le service ferme son flux au déverrouillage. Le panneau doit confirmer, dans les cinq secondes qui suivent la fermeture, que la même session Windows est déverrouillée. Le contrôleur vérifie les certificats, la session Windows, l’instance du panneau, le mot de passe autorisé et les droits de l’opérateur. Le navigateur réutilise le ticket de l’intervention pour négocier un nouveau flux WebRTC dans la même fenêtre. Un changement d’utilisateur, le redémarrage du panneau, une autorisation révoquée ou l’expiration de la fenêtre de reprise imposent une nouvelle demande. Un nouveau verrouillage interrompt la prise en main du bureau.

Le pilote ne prend pas en charge la première ouverture après redémarrage, la déconnexion de l’utilisateur, les sessions RDP, les demandes UAC ou l’envoi de Ctrl+Alt+Suppr. Certains environnements sécurisés et pilotes vidéo peuvent bloquer la capture ou les entrées. Ne pas assouplir les politiques du poste. La validation sur PC physique reste indispensable.

## Retrait et mise à jour

- Pour retirer seulement l’accès au verrouillage, décocher **Déverr. à distance** et confirmer localement. Pour retirer tous les accès, arrêter le partage et révoquer la fiche unique dans la console.
- Pour désinstaller, retirer d’abord cet accès et décocher le lancement automatique. Quitter le client et utiliser **Applications installées → WeRemote → Désinstaller**. L’inscription du profil utilisateur reste disponible pour la version portable. La désinstallation seule peut laisser l’identité machine inactive sur le poste.
- Pour mettre à niveau, fermer les sessions et le client, vérifier puis installer un MSI de version supérieure. Contrôler à nouveau le service et réactiver explicitement l’accès si nécessaire. Voir le [circuit de signature](mises-a-jour.md).

## Délai de première image

Dans les statistiques du lecteur, **Première image** mesure le temps depuis la soumission du code ou du mot de passe jusqu’à la première image présentée par le navigateur. Les navigateurs anciens utilisent le début de lecture. La mesure locale `weremote-first-frame` ne contient aucun identifiant. Comparer plusieurs essais sur le même poste, le même réseau et le même codec. Le délai humain pour communiquer le code est exclu.

## Identifier la personne qui intervient

Dans le panneau WeRemote, la ligne **Technicien** affiche l’adresse du compte authentifié dès la demande et pendant le partage, y compris après un accès par mot de passe sur le bureau interactif. Le champ est en lecture seule et permet de parcourir les adresses longues. Vérifier également l’organisation affichée. Refuser toute intervention inattendue.

Mettre le contrôleur à jour avant les clients. Un ancien contrôleur ne fournit pas cette identité. Lors d’un déverrouillage, le service Windows ne présente pas l’e-mail sur l’écran sécurisé. L’identité apparaît à la reprise sur le bureau utilisateur. L’[historique](controle.md) permet de retrouver le compte après la session.
