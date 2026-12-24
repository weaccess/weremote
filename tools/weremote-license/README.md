# Générateur de licences WeRemote pour Windows x64

[Télécharger weremote-license.exe](https://raw.githubusercontent.com/weaccess/weremote/main/tools/weremote-license/weremote-license.exe) · [Empreinte SHA-256](weremote-license.exe.sha256) · [Guide des licences](../../docs/licences.md)

Le générateur fonctionne hors ligne, sans installer Go. Il utilise la clé privée correspondant à `DIRECTORY_LICENSE_PUBLIC_KEY` sur le contrôleur. **Gardez le fichier `.wrkey` sur le poste de confiance, hors du dépôt.** Si une clé existe déjà, conservez-la. Pour une première installation, suivez le [guide de création de la clé](../../docs/licences.md#1-créer-la-clé-de-lémetteur).

## Générer une licence avec PowerShell

Ouvrez PowerShell dans le dossier contenant l’EXE. Adaptez le chemin de la clé, l’adresse de la console, l’identifiant de l’organisation, les plafonds et la date. L’exemple utilise la révision 3 pour remplacer la révision 2. Pour une première licence, choisissez 1.

```powershell
$key = Join-Path $env:LOCALAPPDATA 'WeRemote-Licences\emetteur.wrkey'
$revision = 3
$tenant = 'weaccess'

$token = .\weremote-license.exe issue `
  -key $key `
  -origin https://remote.weaccess.pro `
  -tenant $tenant `
  -revision $revision `
  -sessions 10 -per-user 3 `
  -users 5 -devices 100 `
  -until 2027-12-31

if ($LASTEXITCODE -ne 0 -or !$token) { throw 'Échec de la génération de licence' }
$token | Set-Content -Encoding ascii -Path ".\${tenant}-v${revision}.wrlicense"
```

Dans **Administration → Paramètres → Licences → Ajouter une licence**, importez le fichier produit, ici `weaccess-v3.wrlicense`, puis cliquez sur **Activer la licence**. Mettez le contrôleur à jour avant le premier import d’une licence avec les plafonds `-users` ou `-devices`.

| Option | Effet dans cet exemple |
| --- | --- |
| `-users 5` | 5 comptes actifs au total, propriétaire compris |
| `-devices 100` | 100 appareils Windows et Android enregistrés, même hors ligne |
| `-sessions 10` | 10 interventions simultanées pour l’organisation |
| `-per-user 3` | 3 interventions simultanées par utilisateur |
| `-until 2027-12-31` | Validité jusqu’au 31 décembre 2027 inclus, en UTC |

À chaque renouvellement, augmentez `-revision` et reprenez tous les plafonds à conserver. Omettre `-users` ou `-devices` laisse le nombre correspondant illimité. Le contrôleur refuse une licence qui prévoit moins de places que les comptes actifs ou les appareils déjà inscrits.

## Vérifier le fichier avant exécution

Cet EXE ne porte pas de signature Authenticode. Comparez le résultat de la commande suivante à l’[empreinte publiée](weremote-license.exe.sha256).

```powershell
Get-FileHash .\weremote-license.exe -Algorithm SHA256
```

Binaire compilé avec Go 1.27.5 depuis les [sources de la révision 5c9bd7e](https://github.com/weaccess/weremote/tree/5c9bd7e43cfec789cdd6169858967145a9d2ad50/cmd/weremote-license).
