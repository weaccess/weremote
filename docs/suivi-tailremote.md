# Suivre les versions officielles de TailRemote

Le workflow [TailRemote Windows x64](https://github.com/weaccess/weremote/actions/workflows/tailremote-windows.yml) consulte la dernière [publication stable](https://github.com/LewisOrton/tailremote/releases/latest) chaque jour à **05 h 17 UTC**. GitHub peut retarder le démarrage. Pour le lancer à la demande, choisir **Run workflow**, sélectionner `main` et cocher `follow`. Sans cette option, il recompile les révisions intégrées.

La vérification initiale compare le commit réel du tag, y compris les tags annotés, la [révision officielle](../integrations/tailremote/revision), celle du [client Windows](../integrations/tailremote/windows-revision), le manifeste et la branche `weaccess/tailremote:weremote`. À version identique, la vérification s’arrête sans compilation Windows. Un tag déplacé, une divergence de branche ou un conflit Git font échouer le contrôle.

## Conditions de fusion

1. Le [script de suivi](../infrastructure/tailremote_sync.py) prépare une fusion Git reproductible et fournit le fichier `tailremote.bundle` dans l’artefact `tailremote-candidate` pendant sept jours.
2. Deux machines Windows isolées compilent la version officielle et la fusion candidate. Les contrôles portent sur les tests natifs, le contrat HTTP, le panneau WeRemote, l’inscription, la disponibilité, les raccourcis, la mise à niveau et le retrait du MSI.
3. Une machine Linux reconstruit la fusion, vérifie les empreintes des fichiers Windows et la révision embarquée, met à jour les modules Web et rejoue les tests de publication, Go, TailRTC et Chromium via TURN.
4. La fusion automatique est réservée aux correctifs de la même série qui satisfont les contrôles ci-dessous. La publication doit provenir de `github-actions[bot]` et désigner explicitement le commit du tag présent sur la branche officielle. La liste autorisée dans `automatic()` couvre certains fichiers de média, de rendu, de débit, de tests et de documentation, ainsi que les ports Linux et macOS. Toute modification d’un fichier adapté par WeRemote impose une revue. Une nouvelle série, une modification de sécurité, de protocole de session, de scripts de construction ou des modules Web appelle aussi une revue.
5. Pour une mise à jour admissible, une machine distincte reconstitue exactement l’arbre Git testé. Elle crée une branche de proposition dans WeRemote, ouvre une demande de fusion, avance la branche `weremote` du fork sans forçage et attend la réussite des tests de cette PR sur la révision exacte. Elle demande ensuite la fusion si la base est inchangée et si GitHub l’autorise. Si une revue reste ouverte ou si le délai de 25 minutes est dépassé, la PR reste en attente avec un avertissement dans Actions. Les règles de `main` s’appliquent. Un échec après l’avancement du fork peut laisser une PR ouverte. Examiner celle-ci avant de relancer.
6. L’intégration des fichiers Windows dans `main` déclenche le circuit habituel de [publication en préversion non signée](mises-a-jour.md). Les consoles avec synchronisation Windows activée récupèrent les nouveaux téléchargements. La mise à jour du contrôleur et l’installation sur les postes restent distinctes.

## Autoriser l’écriture dans les deux dépôts

La veille et les compilations fonctionnent avec le jeton en lecture seule du workflow. Pour l’écriture, le jeton automatique de GitHub Actions est limité au dépôt qui exécute le workflow.

1. Dans [Settings → Environments](https://github.com/weaccess/weremote/settings/environments), créer `tailremote-sync`. Dans **Deployment branches and tags**, choisir **Selected branches and tags** et ajouter uniquement la branche `main`. On peut imposer une approbation humaine ici.
2. Créer un [jeton GitHub à permissions fines](https://github.com/settings/personal-access-tokens/new) pour le propriétaire `weaccess`. Sélectionner uniquement `weaccess/tailremote` et `weaccess/weremote`. Accorder **Contents** et **Pull requests** en lecture et écriture. Conserver la lecture des métadonnées par défaut. Limiter sa durée et prévoir son renouvellement. Ne pas accorder de droits d’administration ni de modification des workflows.
3. Dans les **Environment secrets** de `tailremote-sync`, enregistrer le jeton sous `TAILREMOTE_SYNC_TOKEN`. Ne pas le placer sur le VPS, dans le code ou dans l’environnement de signature Android. Seule la dernière étape d’écriture le reçoit.
4. Lancer `follow` sur `main` pour vérifier la détection. Si les révisions sont à jour, les tâches de compilation et d’écriture sont ignorées. Ce contrôle ne teste donc pas les droits du jeton. Lors du prochain correctif compatible, vérifier le résultat de **promote**, puis la PR et la publication.

Pour suspendre les écritures, retirer le secret et révoquer le jeton. Pour couper aussi la veille, désactiver le calendrier du workflow. Vérifier les notifications d’échec GitHub Actions. GitHub peut suspendre les tâches planifiées d’un dépôt public après 60 jours sans activité.

## En cas de conflit

La version en service reste disponible. Depuis un clone de `weaccess/tailremote`, examiner le tag officiel et le résultat de `git merge-tree --write-tree weremote <commit-officiel>`. Créer une branche de travail depuis `weremote`, résoudre les conflits, puis valider le client et la console ensemble. Conserver l’historique du fork et les vérifications d’identité, de consentement et de confinement réseau. Les [deux conflits de la 2.6.2](tailremote-2.6.2.md) ont nécessité cette procédure pour préserver les autorisations du lecteur WeRemote.
