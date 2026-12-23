# Sessions simultanées et licences

Dans la console, ouvrir **Administration → Paramètres → Licences**. Les compteurs indiquent les places occupées et les plafonds effectifs de l’organisation et du compte. Chaque onglet conserve sa propre intervention. Un appareil déjà en cours de partage conserve ses règles d’accès.

## Offre gratuite

**Un utilisateur et une intervention simultanée par organisation.** Le propriétaire utilise cette place de compte. Windows, Android et les différents navigateurs partagent la même place d’intervention. Le nombre d’appareils inscrits ne change pas.

- Sans licence, le contrôleur refuse les nouvelles invitations de membres, leur activation et les connexions secondaires, y compris par passkey. Les sessions secondaires et les navigateurs de confiance correspondants sont retirés au redémarrage. Les fiches, les comptes et les historiques restent en base.
- Une licence valide rétablit l’accès des comptes encore actifs et permet d’inviter des membres. Les conditions signées limitent les interventions simultanées. Elles ne fixent actuellement aucun plafond de comptes pour les équipes sous licence.
- Avant la mise à jour, lancer [le diagnostic](exploitation.md) et vérifier que chaque propriétaire peut se connecter. Une invitation à créer une organisation indépendante ne consomme aucune place dans l’organisation de l’émetteur.

## Décompte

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

## Émission de licences signées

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
./directory.sh start
./directory.sh status
```

### 2. Émettre une licence pour une organisation

Sur l’ordinateur de l’émetteur, adapter l’identifiant exact de l’organisation, l’origine de la console (`DIRECTORY_ORIGIN`, sans barre finale), les plafonds et le dernier jour de validité inclus en UTC.

```sh
go run ./cmd/weremote-license issue \
  -key "$HOME/.weremote-licences/emetteur.wrkey" \
  -origin https://remote.weaccess.pro -tenant weaccess \
  -revision 1 -sessions 5 -per-user 2 -until 2027-12-31 \
  > weaccess.wrlicense
```

Transmettre le contenu de `weaccess.wrlicense` à l’administrateur concerné. Le jeton contient des informations lisibles sur le contrat. Il ne permet pas de se connecter. À chaque renouvellement ou modification, augmenter la révision pour cette organisation. Une révision identique ou antérieure est refusée.

### 3. Activer dans la console

Dans les cinq minutes qui suivent une connexion par mot de passe et code temporaire ou de secours, le propriétaire, ou un administrateur si une licence est déjà active, ouvre **Administration → Paramètres → Licences**. Dans la carte **Licence de l’organisation**, choisir **Ajouter une licence**. Sélectionner le fichier `.wrlicense` ou coller le jeton signé, puis choisir **Activer la licence**. Le navigateur lit le fichier localement. Seul le jeton est transmis au contrôleur lors de la confirmation. Les changements s’appliquent aux nouvelles interventions sans redémarrage. Vérifier le plafond et l’échéance affichés ainsi que le journal de sécurité.

Si la console indique que la clé publique est absente, suivre l’étape 1 avant de reprendre l’import. Les techniciens peuvent uniquement consulter les plafonds.

- En mode facultatif, seules les organisations qui n’ont jamais activé de licence bénéficient de l’offre gratuite. Une licence expirée, invalide ou dont la clé publique manque bloque les nouveaux partages de cette organisation. Une réduction du plafond ou une expiration laisse les interventions actives se terminer.
- Une fois toutes les organisations équipées, `DIRECTORY_LICENSE_REQUIRED=true` impose une licence dès la première intervention. Relancer le contrôleur après ce changement. Le propriétaire conserve l’accès à la console pour importer une licence.
- En cas de changement de domaine ou de rotation de clé, préparer des licences de révision supérieure pour les organisations concernées. Prévoir une fenêtre de maintenance et conserver les sauvegardes de la base et de la configuration.

Sur site, l’exploitant qui contrôle le serveur, son horloge, son code et la clé publique reste une autorité de confiance. La signature protège les conditions d’usage contre les modifications depuis la console. Une restauration de base peut rétablir une ancienne révision.

## Vérification en développement

Exécuter `make test` pour contrôler les réservations concurrentes, les limites, la vérification des licences et l’isolation des allocations TURN. Pour les essais navigateur avec appareils simulés, préparer [la sonde native](controle.md#vérification) et les [dépendances du pilote HTTPS](securite-console.md), avec Pillow et zxing-cpp pour les QR codes.

```sh
WEREMOTE_CONTROL_TEST=1 python3 tests/directory.py
WEREMOTE_SHARED_TEST=1 WEREMOTE_CONTROL_TEST=lock python3 tests/directory.py
```

Le second scénario vérifie les limites des sessions Windows et Android et enchaîne le verrouillage et le bureau avec une licence d’une place. Les clés d’essai sont éphémères. Ces scénarios valident le fonctionnement à petite échelle.
