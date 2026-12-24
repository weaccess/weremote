# Sessions simultanées et licences

Dans la console, ouvrir **Administration → Paramètres → Licences**. Les compteurs indiquent les places occupées et les plafonds effectifs de l’organisation et du compte. Chaque onglet conserve sa propre intervention. Un appareil déjà en cours de partage conserve ses règles d’accès.

## Offre gratuite

**1 utilisateur, 10 appareils enregistrés et 1 intervention simultanée par organisation.** Le propriétaire utilise la place de compte. Windows et Android partagent les mêmes plafonds.

- Le compteur inclut les postes et téléphones inscrits, même hors ligne. Un appareil sans contact depuis plus de 90 jours compte toujours. La révocation libère sa place. Les anciennes inscriptions déjà expirées restent exclues du décompte. Le service de déverrouillage d’un poste, une assistance Android ponctuelle et les invitations en attente ne consomment aucune place d’appareil.
- À 10 appareils, le contrôleur bloque les nouvelles invitations d’appareils et leur enregistrement, y compris via un ancien code. Deux inscriptions simultanées ne peuvent pas prendre la même dernière place. Un code refusé faute de place reste réutilisable jusqu’à son expiration.
- Un parc qui dépasse déjà 10 appareils reste utilisable. Aucune fiche n’est supprimée ou révoquée automatiquement. Pour ajouter un appareil, revenir sous 10 ou activer une licence valide. Les compteurs apparaissent dans **Ajouter un poste** et **Paramètres → Licences**.
- Sans licence, le contrôleur refuse les nouvelles invitations de membres, leur activation et les connexions secondaires, y compris par passkey. Les sessions secondaires et les navigateurs de confiance correspondants sont retirés au redémarrage. Les fiches, les comptes et les historiques restent en base.
- Une licence valide rétablit l’accès des comptes encore actifs. Les invitations sont possibles tant qu’il reste des places.
- Avant la mise à jour, lancer [le diagnostic](exploitation.md) et vérifier que chaque propriétaire peut se connecter. Une invitation à créer une organisation indépendante ne consomme aucune place dans l’organisation de l’émetteur.

## Plafonds par organisation

Les quatre paramètres du contrat sont signés avec la même clé. Les administrateurs voient le nombre de comptes actifs et d’appareils enregistrés ainsi que leurs plafonds dans **Paramètres → Licences**.

| Option | Exemple | Ce qui compte |
| --- | --- | --- |
| `-users` | `5` | Le propriétaire et jusqu’à quatre autres comptes actifs, administrateurs et techniciens confondus. Désactiver un compte libère sa place. |
| `-devices` | `100` | Les appareils Windows et Android enregistrés, même hors ligne. Les mêmes règles de décompte que pour le parc gratuit s’appliquent. |
| `-sessions` | `10` | Les interventions simultanées de toute l’organisation. |
| `-per-user` | `3` | Les interventions simultanées d’un même compte, tous onglets confondus. |

`-users` et `-devices` sont facultatifs et indépendants. Choisir un entier de 1 à 2 147 483 647. Omettre une option laisse le nombre correspondant illimité. **À chaque nouvelle révision, reprendre tous les plafonds à conserver.** La licence remplace intégralement la précédente.

Les invitations en attente ne réservent aucune place. Le contrôleur vérifie la disponibilité lors de l’invitation puis à l’activation du compte ou à l’enregistrement de l’appareil. Si deux inscriptions demandent la dernière place, une seule aboutit. Quand le plafond est atteint, désactiver un compte ou révoquer un appareil inutilisé, ou augmenter la limite.

Si une licence prévoit moins de places que les comptes actifs ou les appareils déjà inscrits, son import est refusé. La licence en cours et les données restent inchangées. On peut réessayer la même révision une fois le parc ajusté.

## Décompte des interventions

- Un partage Windows ou Android occupe une place dès que le contrôleur accepte la connexion de l’appareil après autorisation. La consultation de l’annuaire, une invitation en attente et un test d’accord ne consomment aucune place.
- Les interventions effectuées avec un compte, y compris l’assistance ponctuelle, comptent pour ce compte, son organisation et le serveur. Plusieurs onglets ou navigateurs utilisant le même compte partagent son plafond.
- La fin du partage libère la place. Le passage de l’écran verrouillé au bureau Windows conserve la même place pendant la transition. En cas d’échec, la réservation expire après quelques secondes.
- Le serveur vérifie la disponibilité lors de la demande puis réserve la place sous verrou au démarrage effectif. Si une autre intervention vient de prendre la dernière place, réessayer après sa fermeture. Il n’y a pas de file d’attente.

## Configuration du contrôleur

Ces réglages facultatifs dans `.env.directory` définissent les plafonds techniques. Les augmenter ne relève pas la limite gratuite.

```dotenv
DIRECTORY_MAX_SESSIONS=50
DIRECTORY_MAX_ORG_SESSIONS=10
DIRECTORY_MAX_USER_SESSIONS=3
DIRECTORY_LICENSE_REQUIRED=false
```

Le plafond serveur s’applique à toutes les organisations. Les trois plafonds acceptent des entiers de 1 à 10 000.

Le plus petit plafond applicable l’emporte. Avec les valeurs ci-dessus et une licence de cinq connexions dont deux par utilisateur, un compte peut ouvrir deux interventions et l’organisation entière peut en ouvrir cinq, sous réserve de la capacité restante du serveur.

Les compteurs sont locaux à **un processus de contrôle**. Ne pas lancer plusieurs répliques pour un même ensemble de licences. Le redémarrage du contrôleur interrompt les interventions. Les licences restent dans PostgreSQL. Ces plafonds sont des règles d’admission. Avant de les augmenter, mesurer le débit entrant et sortant, la latence et la charge du serveur dans les conditions réelles.

## Avant la mise à jour

**Mettre à jour le contrôleur avant d’importer une licence avec `-users` ou `-devices`.** Ces licences portent le préfixe `wr2.` et les anciens contrôleurs les refusent. Les licences `wr1.` existantes restent valides jusqu’à leur échéance, sans plafond d’utilisateurs ni d’appareils. L’émetteur continue à produire le format `wr1.` quand les deux options sont omises.

Sur le VPS, vérifier les paramètres actuels sans afficher les secrets.

```sh
cd /srv/weremote
git rev-parse --short HEAD
grep -E '^(DIRECTORY_ORIGIN|DIRECTORY_LICENSE_PUBLIC_KEY|DIRECTORY_LICENSE_REQUIRED|DIRECTORY_MAX_[A-Z_]*SESSIONS)=' .env.directory
```

- Si une clé publique est déjà utilisée, conserver la clé de signature correspondante et passer directement à l’émission. Changer la clé publique invaliderait les autres licences du serveur.
- Pour une première installation, générer la paire sur le poste de confiance, reporter la seule clé publique dans `.env.directory`, puis redémarrer le contrôleur hors intervention.
- Conserver `DIRECTORY_LICENSE_REQUIRED=false` pour laisser les autres organisations utiliser la formule gratuite. Laisser cette variable vide ou absente a le même effet.
- Après activation, vérifier **Licence active**, l’organisation, la révision, l’échéance et les plafonds. Sauvegarder la base et la configuration, puis suivre le [guide d’exploitation](exploitation.md). Vérifier à nouveau ces éléments après redémarrage.

## Émission de licences signées

**Windows x64** · [Télécharger le générateur et consulter la commande PowerShell](../tools/weremote-license/) pour émettre une licence avec une clé existante.

La signature Ed25519 se vérifie hors ligne, y compris pour un déploiement sur site. L’outil d’émission est fourni avec les sources. Aucune facturation ou validation auprès d’un service externe n’est nécessaire.

### 1. Créer la clé de l’émetteur

Sur un ordinateur de confiance séparé du serveur, à la racine d’une copie du dépôt avec la version de Go indiquée dans `go.mod`, effectuer cette étape **une seule fois**.

```sh
umask 077
mkdir -p "$HOME/.weremote-licences"
go run ./cmd/weremote-license keygen -key "$HOME/.weremote-licences/emetteur.wrkey"
```

Sauvegarder et protéger le fichier privé `.wrkey` hors ligne. Copier **uniquement la ligne publique** `DIRECTORY_LICENSE_PUBLIC_KEY=…` affichée dans le fichier `.env.directory` du contrôleur. Vérifier que `DIRECTORY_LICENSE_REQUIRED=false` pendant la mise en service. Appliquer le changement hors intervention.

```sh
cd /srv/weremote
umask 077
chmod 600 .env.directory
cp .env.directory ".env.directory.avant-licence-$(date +%Y%m%d-%H%M%S)"
nano .env.directory
./directory.sh start
./directory.sh status
```

### 2. Émettre une licence pour une organisation

Sur l’ordinateur de l’émetteur, adapter l’identifiant exact de l’organisation, l’origine de la console (`DIRECTORY_ORIGIN`, sans barre finale), les plafonds et le dernier jour de validité inclus en UTC.

```sh
go run ./cmd/weremote-license issue \
  -key "$HOME/.weremote-licences/emetteur.wrkey" \
  -origin https://remote.weaccess.pro -tenant weaccess \
  -revision 1 -sessions 10 -per-user 3 -users 5 -devices 100 -until 2027-12-31 \
  > weaccess.wrlicense
```

Transmettre le contenu de `weaccess.wrlicense` à l’administrateur concerné. Le jeton contient des informations lisibles sur le contrat. Il ne permet pas de se connecter. À chaque renouvellement ou modification, augmenter la révision pour cette organisation. Une révision identique ou antérieure est refusée.

### Variante PowerShell pour les étapes 1 et 2

Sur le poste de confiance avec Git et Go 1.26 ou plus récent, se placer à la racine du dépôt. Cet exemple de première émission enregistre le fichier privé hors du dépôt, dans le profil de l’utilisateur. Lancer le bloc de génération uniquement si le serveur ne possède pas encore de clé publique et si aucune clé d’émetteur n’existe. Le programme refuse d’écraser une clé existante.

```powershell
$dir = Join-Path $env:LOCALAPPDATA 'WeRemote-Licences'
New-Item -ItemType Directory -Force -Path $dir | Out-Null
$key = Join-Path $dir 'emetteur.wrkey'
go run ./cmd/weremote-license keygen -key $key
if ($LASTEXITCODE -ne 0) { throw 'Échec de la génération de clé' }
```

Pour émettre la première licence de `weaccess` avec cette clé, ou une clé existante au même emplacement, choisir les paramètres du contrat avant d’exécuter ce bloc.

```powershell
$dir = Join-Path $env:LOCALAPPDATA 'WeRemote-Licences'
$key = Join-Path $dir 'emetteur.wrkey'
$token = go run ./cmd/weremote-license issue -key $key -origin https://remote.weaccess.pro -tenant weaccess -revision 1 -sessions 10 -per-user 3 -users 5 -devices 100 -until 2027-12-31
if ($LASTEXITCODE -ne 0) { throw 'Échec de la signature' }
$token | Set-Content -Encoding ascii -Path "$dir\weaccess.wrlicense"
Invoke-Item $dir
```

Avec l’exécutable Windows déjà compilé dans le dossier courant, remplacer `go run ./cmd/weremote-license` par `.\weremote-license.exe`. Seul l’émetteur a besoin du fichier de clé privée.

### 3. Activer dans la console

Dans les cinq minutes qui suivent une connexion par mot de passe et code temporaire ou de secours, le propriétaire, ou un administrateur si une licence est déjà active, ouvre **Administration → Paramètres → Licences**. Dans la carte **Licence de l’organisation**, choisir **Ajouter une licence**. Sélectionner le fichier `.wrlicense` ou coller le jeton signé, puis choisir **Activer la licence**. Le navigateur lit le fichier localement. Seul le jeton est transmis au contrôleur lors de la confirmation. Les changements s’appliquent aux nouvelles interventions sans redémarrage. Vérifier le plafond et l’échéance affichés ainsi que le journal de sécurité.

Si la console indique que la clé publique est absente, suivre l’étape 1 avant de reprendre l’import. Les techniciens peuvent uniquement consulter les plafonds.

- En mode facultatif, seules les organisations qui n’ont jamais activé de licence bénéficient de l’offre gratuite. Une licence expirée, invalide ou dont la clé publique manque bloque les nouveaux partages de cette organisation. Le plafond de 10 appareils s’applique aussi aux nouvelles inscriptions tant que la licence est invalide, expirée ou obligatoire et absente. Une licence expirée qui prévoyait moins de 10 appareils conserve ce plafond plus bas. Une réduction du plafond ou une expiration laisse les interventions actives se terminer.
- Une fois toutes les organisations équipées, `DIRECTORY_LICENSE_REQUIRED=true` impose une licence dès la première intervention. Relancer le contrôleur après ce changement. Le propriétaire conserve l’accès à la console pour importer une licence.
- En cas de changement de domaine ou de rotation de clé, préparer des licences de révision supérieure pour les organisations concernées. Prévoir une fenêtre de maintenance et conserver les sauvegardes de la base et de la configuration.

Sur site, l’exploitant qui contrôle le serveur, son horloge, son code et la clé publique reste une autorité de confiance. La signature protège les conditions d’usage contre les modifications depuis la console. Une restauration de base peut rétablir une ancienne révision.

## Vérification en développement

Exécuter `make test` pour contrôler les réservations concurrentes, les limites, la vérification des licences et l’isolation des allocations TURN. Pour les essais navigateur avec appareils simulés, préparer [la sonde native](controle.md#vérification) et les [dépendances du pilote HTTPS](securite-console.md), avec Pillow et zxing-cpp pour les QR codes.

```sh
WEREMOTE_CONTROL_TEST=1 python3 tests/directory.py
WEREMOTE_SHARED_TEST=26443 WEREMOTE_PUBLIC_TEST=1 WEREMOTE_CONTROL_TEST=lock python3 tests/directory.py
```

Le second scénario met quatre inscriptions Windows et Android en concurrence pour une dixième place, vérifie la révocation, l’import de licence et le maintien du parc existant. Il teste ensuite les inscriptions concurrentes au dernier emplacement d’appareil ou de compte sous licence, le refus d’une révision trop petite et la libération d’une place par désactivation. Il vérifie aussi les limites des sessions Windows et Android et enchaîne le verrouillage et le bureau avec une licence d’une place. Les clés d’essai sont éphémères. Ces scénarios valident le fonctionnement à petite échelle.
