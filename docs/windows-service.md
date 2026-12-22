# Pilote Windows x64 avec service

Le MSI installe le même client que le téléchargement portable sous `%ProgramFiles%\WeRemote`, un raccourci **WeRemote** et le service **WeRemoteLock**. Le service démarre avec Windows, avec l’accès désactivé. L’activation est réservée à l’administrateur local. Le pilote vise une session utilisateur déjà ouverte sur la console physique et verrouillée avec **Windows + L**.

L’accès à l’écran verrouillé a une fiche, un certificat machine et un mot de passe WeRemote dédiés. Cela permet de le révoquer sans toucher à la fiche de travail. Le service utilise le compte LocalSystem pour l’intégration Windows. Aucun port entrant à ouvrir sur le PC. Le son et le presse-papiers sont exclus de ce mode.

### Version de référence

Le [test Windows du pilote](https://github.com/weaccess/weremote/actions/runs/51050909817) utilise TailRemote **2.4.0**, révision WeRemote **e0192826**, version du MSI **2.4.20**. Les 17 tests natifs, l’inscription locale en TLS, le démarrage du service sans accès actif, la conformité du fichier installé et la désinstallation ont été vérifiés. Les empreintes de la version distribuée figurent dans [windows.json](../cmd/directory/web/windows.json).

## Essai sur WIN10-TEST

1. Prévoir un accès physique et un compte Windows de test. Utiliser un poste isolé, à jour et autorisé à tester des logiciels non signés. Quitter la version portable par l’icône de notification après avoir décoché son lancement automatique. Conserver le fichier pour le retour arrière.
2. Dans **Déploiement**, télécharger **WeRemote-x64.msi**. Comparer l’empreinte au manifeste de la révision approuvée depuis un canal de confiance. La comparaison intégrée au navigateur détecte une erreur de transfert. Elle ne garantit pas l’identité de l’éditeur.
3. Depuis PowerShell, dans le dossier du téléchargement, installer et contrôler le service.

```powershell
Get-FileHash .\WeRemote-x64.msi -Algorithm SHA256
Start-Process msiexec.exe -ArgumentList '/i "WeRemote-x64.msi" /norestart' -Wait
Get-Service WeRemoteLock
Get-ItemPropertyValue 'HKLM:\Software\WeRemote\Lock' Enabled
```

Le service doit être en cours d’exécution et la valeur doit être **0**. Si la politique Windows bloque l’installation, attendre une version signée. Conserver les protections du poste.

4. Ouvrir **WeRemote** depuis le menu Démarrer avec le même profil Windows. Vérifier la fiche habituelle et réactiver le lancement à l’ouverture de session si souhaité.
5. Avec le compte propriétaire, se reconnecter par mot de passe et second facteur. Dans les cinq minutes, choisir **Ajouter un poste → Écran verrouillé · MSI uniquement**. Générer une nouvelle invitation avec un alias explicite, par exemple `WIN10-TEST · Verrouillage`.
6. Dans l’application installée, cliquer sur **Déverr. à distance**, valider l’élévation Windows, vérifier `directory.remote.weaccess.pro`, coller ce code et choisir un mot de passe WeRemote unique de 14 à 64 caractères ASCII imprimables sans espace, dont une lettre et un chiffre. Conserver ce secret dans un coffre distinct des identifiants Windows.
7. Terminer tout partage puis verrouiller le PC avec **Windows + L**. Depuis un autre appareil, attendre la disponibilité de la fiche dédiée et ouvrir **Mot de passe** avec le secret WeRemote. La console exige à nouveau une connexion avec second facteur datant de moins de cinq minutes pour ouvrir une intervention.
8. Vérifier la présence de l’écran verrouillé avant d’utiliser un compte Windows de test. Windows vérifie lui-même les identifiants. Le flux doit cesser au déverrouillage. Pour poursuivre, se reconnecter sur la fiche habituelle avec ses propres autorisations. L’état de disponibilité peut persister jusqu’à 20 secondes en cas de coupure.

Le pilote ne prend pas en charge la première ouverture après redémarrage, la déconnexion de l’utilisateur, les sessions RDP, les demandes UAC ou l’envoi de Ctrl+Alt+Suppr. Certains environnements sécurisés et pilotes vidéo peuvent bloquer la capture ou les entrées. Ne pas assouplir les politiques du poste. La validation sur PC physique reste indispensable.

## Retrait et mise à jour

- Pour supprimer l’accès, utiliser **Déverr. à distance → Désactiver et dissocier**, puis révoquer la fiche dédiée dans la console. Vérifier le refus d’une nouvelle demande. En urgence, révoquer d’abord la fiche dans la console et arrêter le service localement.
- Pour désinstaller, retirer d’abord cet accès et décocher le lancement automatique. Quitter le client et utiliser **Applications installées → WeRemote → Désinstaller**. L’inscription du profil utilisateur reste disponible pour la version portable. La désinstallation seule peut laisser l’identité machine inactive sur le poste.
- Pour mettre à niveau, fermer les sessions et le client, vérifier puis installer un MSI de version supérieure. Contrôler à nouveau le service et réactiver explicitement l’accès si nécessaire. Voir le [circuit de signature](mises-a-jour.md).

## Délai de première image

Dans les statistiques du lecteur, **Première image** mesure le temps depuis la soumission du code ou du mot de passe jusqu’à la première image présentée par le navigateur. Les navigateurs anciens utilisent le début de lecture. La mesure locale `weremote-first-frame` ne contient aucun identifiant. Comparer plusieurs essais sur le même poste, le même réseau et le même codec. Le délai humain pour communiquer le code est exclu.
