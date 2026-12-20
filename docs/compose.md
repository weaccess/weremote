# Laboratoire WeRemote avec Docker Compose

Le navigateur et Docker doivent fonctionner sur le même poste. Le conteneur regroupe la console, l’API, le relais TURN et la sonde TailRTC. Il produit une mire animée. Le mode par défaut fonctionne seul. Le [profil Headscale](headscale.md) ajoute le serveur de coordination et son propre stockage.

## Lancement

Depuis la racine du dépôt, avec Docker Compose v2 prenant en charge `--wait` et un moteur Docker local récent, lancer `./start.sh`. Le script enchaîne les deux commandes suivantes, utilisables aussi directement dans un terminal sans shell POSIX.

```sh
docker compose up --build -d --wait
docker compose exec -T weremote cat /run/weremote/url
```

La première construction télécharge les images de base, les paquets Debian, les modules Go et les sources publiques de LewisOrton/tailremote à la révision fixée dans `integrations/tailremote/revision`. L’image finale contient les exécutables, les bibliothèques nécessaires et les ressources du test. La compilation a besoin d’Internet. La session vidéo locale fonctionne sans serveur externe.

Le lien contient un secret. Ouvrir le lien complet sur la machine Docker avec Chromium puis lancer le test. La console enlève le fragment de la barre d’adresse. Pour rouvrir le test, répéter la commande `docker compose exec`. Conserver le lien hors des journaux, captures et tickets de support.

## Réseau et sécurité

| Usage | Port par défaut sur l’hôte | Destination |
| --- | --- | --- |
| Console et API HTTP | 127.0.0.1:8787/TCP | 8080/TCP dans le conteneur |
| Navigateur vers le relais TURN | 127.0.0.1:3478/TCP | 3478/TCP pendant la réservation |
| Relais vers la sonde | Aucun port publié | UDP sur la boucle locale du conteneur |

Le contrôle de santé vérifie la présence du lien et la réponse HTTP de la console. L’ouverture du relais attend la réservation. Seul le test avec Chromium vérifie la vidéo et les canaux.

Le processus tourne sans privilèges, avec le système de fichiers en lecture seule et un petit volume en mémoire pour le lien. L’arrêt du conteneur détruit les réservations et le lien. Aucun accès au bureau ni périphérique hôte n’est requis. Conserver les publications sur 127.0.0.1 et le réseau Docker dédié. Ne pas utiliser le réseau hôte, publier ces ports sur Internet ou ajouter de conteneur tiers à ce réseau.

## Changer les ports

Si un port est occupé, créer ou compléter le fichier `.env` à la racine. Choisir deux ports TCP libres, différents et compris entre 1024 et 65535.

```dotenv
WEREMOTE_HTTP_PORT=18787
WEREMOTE_TURN_PORT=13478
```

Relancer `docker compose up -d --wait` et récupérer le nouveau lien. Compose applique les mêmes valeurs à la publication des ports et aux adresses que reçoit le navigateur. Utiliser l’adresse exacte fournie, y compris 127.0.0.1. L’API vérifie l’origine et le nom d’hôte.

## Mise à jour et diagnostic

```sh
git pull --ff-only
docker compose up -d --build --wait
docker compose ps
docker compose logs --tail 50 weremote
docker compose exec -T weremote cat /run/weremote/url
```

Une reconstruction peut interrompre une session. Pour arrêter le laboratoire, exécuter `docker compose down`. Le laboratoire vidéo seul ne garde aucune donnée. Avec Headscale, utiliser `docker compose --profile headscale down` et conserver le volume des données.

- **Lien refusé** — récupérer le lien du conteneur actif après chaque redémarrage.
- **Session déjà ouverte** — arrêter le test dans l’autre onglet ou attendre l’expiration de la réservation.
- **Console accessible mais vidéo absente** — vérifier la prise en charge de H.265 Main ou H.264 dans WebRTC, l’accès au port TURN et les règles WebRTC du navigateur. Le navigateur doit partager la machine qui publie les ports.
- **Échec du téléchargement pendant la compilation** — vérifier l’accès du moteur Docker aux registres, à Debian, à GitHub et aux modules Go, ainsi que la configuration du proxy de l’organisation.

## Proxy HTTPS d’entreprise

Si le proxy intercepte HTTPS et que la compilation refuse les certificats des téléchargements Go ou Git, fournir le chemin absolu du fichier PEM regroupant les autorités publiques et celles de l’entreprise. Sur Debian, une fois la confiance de l’hôte configurée, on peut lancer la commande suivante.

```sh
WEREMOTE_BUILD_CA=/etc/ssl/certs/ca-certificates.crt ./start.sh
```

Le script ajoute `compose.ca.yaml` à la construction. BuildKit monte le fichier en lecture seule pendant les deux étapes de téléchargement. Les certificats d’entreprise ne sont pas copiés dans les couches de l’image. Ce réglage ne change pas la confiance du moteur Docker pour le téléchargement des images de base.

## Test automatisé facultatif

Avec Chromium et les dépendances Python de `tests/requirements.txt` sur l’hôte, lancer les commandes ci-dessous sur un laboratoire disponible. Ce test ouvre de vraies sessions et vérifie aussi le refus d’un second onglet.

```sh
python3 tests/connectivity.py --compose
RUNS=3 CHECK_EXPIRY=1 python3 tests/connectivity.py --compose
```

La deuxième commande laisse le serveur expirer une session alors que le script du navigateur est suspendu, puis vérifie la disponibilité du poste pour un autre onglet.
