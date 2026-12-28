# Signature automatique des APK Android

Le workflow [Android assistance](https://github.com/weaccess/weremote/actions/workflows/android.yml) signe l’APK de diffusion `pro.weaccess.assist` après compilation, contrôles et réussite des essais du pilote sur Android 8 et 15. Il utilise un runner GitHub distinct. La machine de l’éditeur peut être éteinte. Le pilote conserve son certificat temporaire. Le bundle Google Play reste réservé à la [clé d’import Play](google-play/README.md).

L’APK signé et `SHA256SUMS` sont publiés sur [GitHub Releases](https://github.com/weaccess/weremote/releases) sous un tag `android-vX.Y.Z`. **Le téléchargement est public, sans compte GitHub.** Les artefacts de compilation restent disponibles sept jours. La publication sur GitHub Releases est durable. Une nouvelle compilation du même numéro vérifie les fichiers existants sans les écraser. Le [VPS peut les récupérer automatiquement](#récupération-automatique-sur-le-vps). La publication ne change ni les autorisations de l’application ni les contrôles de Play Protect.

**Passage à la version 0.10.0** — L’APK universel contient les bibliothèques WebRTC pour quatre architectures. Mettre à jour le contrôleur et le service `sync` avec `git pull --ff-only` et `./directory.sh start`, puis contrôler `./directory.sh sync-status`. Le nouveau plafond de téléchargement est de 32 Mo. Les services antérieurs refusent ce fichier de plus de 16 Mo et conservent leur copie précédente.

## Avant la première activation

- Dans [Settings → Rules](https://github.com/weaccess/weremote/settings/rules), protéger `main`. Restreindre les droits d’écriture, interdire les poussées forcées et exiger une revue des changements de workflows et de scripts de signature. Toute personne pouvant modifier sans contrôle le code exécuté dans l’environnement de production pourrait récupérer la clé ou signer une version non autorisée.
- Utiliser un poste de confiance Ubuntu, Debian ou WSL avec les [outils de signature](android.md#préparer-le-poste-de-signature) et une version récente de [GitHub CLI](https://cli.github.com/) prenant en charge `gh variable set --env`. Le compte GitHub doit pouvoir administrer les environnements, les secrets et les variables du dépôt.
- Sauvegarder `~/.weremote-signing/` dans un emplacement protégé et le mot de passe séparément. GitHub ne permet pas de relire la clé déposée. Le script utilise le fichier `android.p12`, l’alias `weremote` et le certificat référencé dans `weremote-android.json`. Si une clé a déjà servi, restaurer cette clé et son historique. Ne jamais en recréer une pour résoudre une erreur de mise à jour.

Depuis la racine du dépôt vérifié, mettre le code à jour et s’authentifier.

```sh
git switch main
git pull --ff-only
gh auth login --hostname github.com --web
gh auth status --hostname github.com
```

**Première signature uniquement**, si aucune clé de diffusion n’existe encore, générer la clé et sa référence locale, puis effectuer la sauvegarde.

```sh
python3 integrations/android/sign_release.py --init
```

## Activer la signature

Lire le [script de configuration](../integrations/android/setup_github_signing.py), puis l’exécuter une seule fois depuis le poste qui détient la clé. Le mot de passe est demandé dans le terminal.

```sh
python3 integrations/android/setup_github_signing.py
```

Le script configure l’environnement [android-production](https://github.com/weaccess/weremote/settings/environments), vérifie que seule la branche `main` est autorisée et refuse les autres branches ou tags. Il conserve les règles de revue déjà en place. Un environnement avec approbation manuelle attendra la validation d’un réviseur avant chaque signature.

| Emplacement | Paramètres |
|---|---|
| Secrets de l’environnement `android-production` | `ANDROID_KEYSTORE_B64` et `ANDROID_KEYSTORE_PASSWORD`, chiffrés par GitHub CLI avant l’envoi |
| Variable de cet environnement | `ANDROID_CERT_SHA256`, empreinte publique vérifiée avec le certificat local |
| Variable du dépôt | `ANDROID_SIGNING_ENABLED=true`, activée en dernier |

Si GitHub renvoie 403, vérifier les droits du compte et les politiques de l’organisation. Si l’environnement existe avec des règles incompatibles, choisir **Deployment branches and tags → Selected branches and tags** et ne garder que la branche `main`. Relancer le script. Ne jamais placer ces secrets au niveau du dépôt ou les envoyer par messagerie.

## Générer et récupérer un APK

Les modifications Android sur `main` déclenchent déjà le workflow. Pour lancer la première compilation sans attendre un nouveau commit, utiliser les commandes suivantes.

```sh
gh workflow run android.yml --repo weaccess/weremote --ref main
gh run list --repo weaccess/weremote --workflow android.yml --branch main --limit 3
```

Dans Actions, vérifier la révision, le succès des essais et celui de **Sign release APK**. Le job est ignoré sur `ci/android`, les forks et tant que la variable d’activation est absente. La signature contrôle le SHA-256 transmis par la compilation, le paquet, le serveur, la version et le certificat. Pour une nouvelle livraison, augmenter `versionCode` et `versionName`. Vérifier ensuite le succès de **Publish signed Android release**. Pour télécharger directement l’artefact avec GitHub CLI, utiliser les commandes suivantes.

```sh
read -r -p "Numéro d’exécution GitHub validé : " RUN_ID
gh run download "$RUN_ID" --repo weaccess/weremote \
  --name weremote-android-signed --dir ".android-release/$RUN_ID"
(cd ".android-release/$RUN_ID" && sha256sum -c SHA256SUMS)
```

## Récupération automatique sur le VPS

**Après activation, chaque version Android stable publiée est proposée à tous les administrateurs de la console.** Prévoir une fenêtre sans intervention pour le premier redéploiement du contrôleur. Les mises à jour suivantes de l’APK s’effectuent à chaud. Aucune installation automatique n’est effectuée sur les téléphones.

### Activer une seule fois

1. Vérifier la sauvegarde du serveur, de `.env.directory` et du volume PostgreSQL. La diffusion nécessite le [port HTTPS partagé](port-partage.md). À partir de la version 0.8.0, le même APK signé accepte le serveur de chaque installation. Le serveur par défaut reste celui de WeAccess pour les profils existants. Elle nécessite Docker Compose et un accès HTTPS sortant vers GitHub. Aucun jeton GitHub, mot de passe de signature ou accès SSH entrant depuis GitHub n’est requis.
2. Sur le poste de signature, retrouver l’empreinte publique du certificat avec la commande ci-dessous. La comparer à celle de la compilation validée. Utiliser les 64 caractères hexadécimaux en minuscules. Ne pas utiliser l’empreinte de l’APK, qui change à chaque version.

```sh
python3 -c 'import json,pathlib; print(json.loads((pathlib.Path.home()/".weremote-signing/weremote-android.json").read_text())["certificate"])'
```

3. Sur le VPS, saisir cette empreinte à l’invite.

```sh
cd /srv/weremote
git pull --ff-only
read -r -p "SHA-256 du certificat Android : " CERT
./directory.sh android-enable "$CERT"
./directory.sh status
./directory.sh android-status
```

La commande vérifie l’hôte et le certificat déjà configuré, puis active Android dans le [service commun `sync`](mises-a-jour.md#synchronisation-des-clients). La première synchronisation doit réussir avant l’ajout de `DIRECTORY_ANDROID_AUTO_CERT` à `.env.directory` et le redéploiement de la console. Si cette première étape échoue, consulter les journaux affichés et reprendre la commande d’activation. Après activation, `./directory.sh android-status` affiche les journaux Android et `./directory.sh sync-status` affiche aussi les contrôles Windows si cette plateforme est activée. Les démarrages suivants utilisent `./directory.sh start`.

4. Dans **Administration → Déploiement → Android**, contrôler la version, la disparition de l’avertissement du pilote et l’empreinte du fichier. Essayer le téléchargement et le QR code. Depuis le pilote, une dernière inscription de la version de diffusion reste nécessaire.

### Contrôles et exploitation

- Le service examine les 50 publications les plus récentes toutes les 15 minutes. Il retient la version numérique la plus élevée parmi les tags `android-vX.Y.Z` publiés, hors brouillons et préversions. Après une erreur, il réessaie au bout de deux minutes.
- Il vérifie la taille, les empreintes, la signature APK, le certificat enregistré, l’identité `pro.weaccess.assist`, le serveur, la version, le niveau minimal Android et le code DEX. Depuis la version 0.10.0, les empreintes incluent aussi les bibliothèques natives de chaque architecture. Toute nouvelle version doit augmenter `versionCode` et changer `versionName`. Une version déjà publiée ne peut pas être remplacée sous le même numéro.
- Le volume Docker `android-publications` est indépendant de la base. Seul le synchroniseur y écrit. Le contrôleur relit les métadonnées toutes les 15 secondes et conserve le dernier APK valide en mémoire si l’actualisation échoue. Le QR code précédent est invalidé. En cas d’indisponibilité de GitHub, la copie locale permet un redémarrage. Conserver ce volume lors des opérations de maintenance.
- Si une version locale de même numéro présente une autre empreinte, conserver la diffusion existante et publier une version supérieure. La synchronisation ne modifie ni le code du contrôleur ni ses paramètres de sécurité. Déployer d’abord le contrôleur si une évolution de protocole le nécessite.
- Pour revenir au canal manuel, attendre la fin des interventions, lancer `./directory.sh stop`, retirer uniquement `DIRECTORY_ANDROID_AUTO_CERT` de `.env.directory`, vérifier les paramètres de l’APK manuel puis lancer `./directory.sh start`. Sans APK manuel configuré, le pilote sera proposé. Éviter toute rétrogradation sur les appareils.

## Transfert manuel sans synchronisation automatique

Mettre à jour la copie du dépôt sur le VPS et sur le poste de publication. Comparer les révisions. Conserver l’historique de confiance `~/.weremote-signing/weremote-android.json` sur ce poste. La clé privée peut rester dans la sauvegarde hors ligne.

```sh
python3 integrations/android/sign_release.py \
  --signed-apk ".android-release/$RUN_ID"/WeRemote-Assistance-*.apk \
  --deploy codex@vps.exemple.fr --port 32133
```

Le poste vérifie la signature, le certificat déjà enregistré, le contenu de l’APK et son numéro de version. En cas d’écart pour une version déjà publiée, conserver l’APK précédent et produire une nouvelle version. Après transfert, sauvegarder l’historique et [redémarrer sur le VPS](android.md#publier-une-version) hors intervention.

## Suspendre la signature

```sh
gh variable set ANDROID_SIGNING_ENABLED --repo weaccess/weremote --body false
```

Cette commande suspend les prochaines signatures. Pour retirer l’accès à la clé, annuler les exécutions en cours et supprimer aussi les deux secrets de l’environnement dans GitHub. Les installations existantes conservent leur signature.
