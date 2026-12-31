# Étape 4A — Hôte Windows natif de TailRemote

Le but est de conserver la capture Windows, les encodeurs matériels et le lecteur web de TailRemote. On commence par compiler et tester l’application complète à partir des sources officielles, avant toute adaptation. L’[étape 4B](annuaire.md) ajoute l’enregistrement dans une édition distincte. Le pilote de [mire sur le VPS](wan.md) reste indépendant.

## Reproduire la compilation

Dans le dépôt WeRemote, ouvrir [Actions → TailRemote Windows x64](https://github.com/weaccess/weremote/actions/workflows/tailremote-windows.yml), puis choisir **Run workflow** sur la branche à vérifier. Le contrôle est également lancé quand la révision, le script ou le workflow change sur `main`.

Le [script de construction](../integrations/tailremote/windows.py) récupère depuis LewisOrton/tailremote le commit exact de [revision](../integrations/tailremote/revision), dans un répertoire neuf. La version intégrée est [v2.6.1](https://github.com/LewisOrton/tailremote/tree/e2adb37a84fefba76d1cbda851d440095f51fbc1). Il lit la version du journal des changements et la transmet explicitement aux scripts officiels, qui utilisent sinon `2.0.0` par défaut. Le workflow utilise la même image Windows que le projet officiel (`windows-latest`) et un accès GitHub en lecture seule.

Le workflow compile deux éditions en parallèle. Le paquet de référence est `tailremote-official-windows-x64-unsigned`. Le paquet `tailremote-weremote-windows-x64-unsigned` utilise le [commit du fork](../integrations/tailremote/windows-revision) et passe aussi les tests du panneau Windows, de l’inscription par certificat et de la disponibilité. Le test vérifie l’absence d’écoute TCP du client pendant la disponibilité et le partage. La branche `main` de TailRemote reste réservée au suivi officiel. Le [suivi des versions stables](suivi-tailremote.md) distingue les correctifs admissibles à une fusion automatique et les versions qui nécessitent une revue.

Chaque paquet contient le ZIP portable non signé, le rapport CTest et `build.json` avec la révision et le SHA-256 du ZIP intérieur. Il reste disponible sept jours dans les résultats GitHub Actions. Aucun déploiement automatique n’est effectué.

### Lancer sur un PC de développement

Prévoir Git, PowerShell 7, Python 3, CMake 3.24 ou supérieur, Visual Studio 2022 Build Tools avec C++ x64 et un SDK Windows 10 ou 11 récent, ainsi que Node.js et npm. Utiliser un chemin court pour le dépôt. Depuis la racine de WeRemote dans PowerShell, exécuter les commandes suivantes.

```powershell
$env:ESBUILD_VERSION = "0.28.2"
$tools = Join-Path (Get-Location) ".build\tools"
npm install --ignore-scripts --prefix "$tools" "@esbuild/win32-x64@$env:ESBUILD_VERSION"
if ($LASTEXITCODE) { throw "Échec de l’installation d’esbuild" }
$env:ESBUILD_PATH = Join-Path $tools "node_modules\@esbuild\win32-x64\esbuild.exe"
npm install -g --ignore-scripts terser@5.44.1
python -m pip install zopfli==0.4.3
python integrations/tailremote/windows.py
```

Ajouter `--weremote` pour compiler le fork avec la fonction d’enregistrement. Le script affiche le répertoire de travail `.build/win-…`. Il vérifie le commit, compile en Release x64, lance les deux exécutables avec `--help`, exécute les tests unitaires Windows et les tests HTTP officiels sur la boucle locale. Il vérifie ensuite l’intégrité du ZIP et la présence de l’application, du lanceur, du lecteur web et des licences. La commande `python3 integrations/tailremote/windows.py --source-only` permet de vérifier uniquement la récupération des sources depuis Linux.

Pour préparer un MSI local, utiliser `python integrations/tailremote/windows.py --weremote --build-number N`, puis le même nombre pour `installer.ps1 -Build N`. Remplacer `N` par un entier entre 1 et 65 535. GitHub Actions utilise automatiquement son numéro d’exécution. L’EXE et le MSI portent la version WeRemote `X.Y.N`. Le champ `version` de `build.json` conserve le numéro complet de TailRemote pour le suivi du moteur.

Le test WeRemote `tests/windows/dialog.py` vérifie le texte du pied de fenêtre via UI Automation. Pour contrôler le panneau **officiel**, utiliser une session Windows interactive de test. Depuis le répertoire de travail affiché par le script, lancer le test officiel avec son serveur local simulé.

```powershell
pwsh -NoProfile -File .\src\tests\gui\windows_ui_smoke.ps1 -ExePath .\cache\build-x64\Release\TailRemote.exe
```

Le test du panneau ne mesure ni la capture du bureau, ni l’encodage matériel HEVC, ni la traversée de NAT. Ces essais nécessiteront une session sur le Windows 10 pilote après raccordement.

## Contrôles de compatibilité

| Étape | Critère de validation |
|---|---|
| 4B · Annuaire | Un poste volontairement enrôlé apparaît en ligne, puis hors ligne à la déconnexion. Un code consommé ou expiré et un certificat révoqué sont refusés. L’enrôlement seul n’accorde aucun accès au bureau. |
| 4C · Session native | Le contrôleur vérifie les droits de l’opérateur pour le poste et son organisation. L’hôte vérifie une autorisation à usage unique et recueille le consentement local avant le démarrage de la capture. L’arrêt local et la révocation mettent fin à la session. |
| 4D · Deux réseaux | Depuis deux accès Internet, vérifier le flux natif, le codec réellement négocié, le repli H.264, la coupure du relais et le refus d’une reprise sans nouvelle autorisation. |

Conserver les protections Tailscale et LAN existantes. L’hôte distingue actuellement ces deux modes dans `Host.cpp`, `HostAuth.cpp` et `HostSessionRoutes.cpp`. La propriété de la session doit être liée à l’opérateur autorisé. Une adresse commune de relais ne permet pas de le distinguer des autres opérateurs.

Deux points sont à vérifier au raccordement. D’une part, `web/session.js` démarre sans serveur ICE et le relais du pilote utilise TURN. D’autre part, TailRTC peut écouter sur toutes les interfaces. L’adresse annoncée dans la négociation WebRTC ne détermine pas les interfaces d’écoute. Contrôler les sockets réellement ouverts et l’absence d’exposition du poste sur le LAN. Pour un premier essai en lecture seule, appliquer cette restriction dans l’hôte, y compris pour les canaux de données et les transferts.

Pour chaque mise à jour, comparer la branche officielle avec `make upstream-status`, examiner le changement de révision, puis rejouer cette compilation et les [tests du transport](audit-tailremote.md#suivre-la-branche-officielle).

Voir le [guide de prise en main](controle.md) pour le test du flux réel depuis l’annuaire.
