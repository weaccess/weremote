# Signature automatique des APK Android

Le workflow [Android assistance](https://github.com/weaccess/weremote/actions/workflows/android.yml) signe l’APK de diffusion `pro.weaccess.assist` après compilation, contrôles et réussite des essais du pilote sur Android 8 et 15. Il utilise un runner GitHub distinct. La machine de l’éditeur peut être éteinte. Le pilote conserve son certificat temporaire. Le bundle Google Play reste réservé à la [clé d’import Play](google-play/README.md).

Le déploiement sur le VPS reste manuel. **Le dépôt est public.** Toute personne connectée à GitHub ayant accès au dépôt pourra télécharger l’APK signé pendant sept jours. La configuration ne change ni les autorisations de l’application ni les contrôles de Play Protect.

## Avant la première activation

- Dans [Settings → Rules](https://github.com/weaccess/weremote/settings/rules), protéger `main`. Restreindre les droits d’écriture, interdire les poussées forcées et exiger une revue des changements de workflows et de scripts de signature. Toute personne pouvant modifier sans contrôle le code exécuté dans l’environnement de production pourrait récupérer la clé ou signer une version non autorisée.
- Utiliser un poste de confiance Ubuntu, Debian ou WSL avec les [outils de signature](android.md#préparer-le-poste-de-signature) et une version récente de [GitHub CLI](https://cli.github.com/) prenant en charge `gh variable set --env`. Le compte GitHub doit pouvoir administrer les environnements, les secrets et les variables du dépôt.
- Sauvegarder `~/.weremote-signing/` dans un emplacement protégé et le mot de passe séparément. GitHub ne permet pas de relire la clé déposée. Le script utilise le fichier `android.p12`, l’alias `weremote` et le certificat référencé dans `weremote-android.json`. Si une clé a déjà servi, restaurer cette clé et son historique. Ne jamais en recréer une pour résoudre une erreur de mise à jour.

Depuis la racine du dépôt vérifié, mettre le code à jour et s’authentifier.

```sh
git switch main
git pull --ff-only
gh auth login --hostname github.com --web --git-protocol https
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

Dans Actions, vérifier la révision, le succès des essais et celui de **Sign release APK**. Le job est ignoré sur `ci/android`, les forks et tant que la variable d’activation est absente. La signature contrôle le SHA-256 transmis par la compilation, le paquet, le serveur, la version et le certificat. Pour une nouvelle livraison, augmenter `versionCode` et `versionName`. Le contrôleur doit intégrer la [même compilation](android.md#fonctionnement-et-vérifications) avant tout déploiement.

```sh
read -r -p "Numéro d’exécution GitHub validé : " RUN_ID
gh run download "$RUN_ID" --repo weaccess/weremote \
  --name weremote-android-signed --dir ".android-release/$RUN_ID"
(cd ".android-release/$RUN_ID" && sha256sum -c SHA256SUMS)
```

## Transférer au VPS sur décision de l’administrateur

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
