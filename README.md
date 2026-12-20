# WeRemote

WeRemote prépare un annuaire centralisé de postes pour une console web, en cloud multi-tenant ou sur site. Ce premier jalon teste la liaison avec **TailRTC**, le moteur WebRTC de [TailRemote](https://github.com/LewisOrton/tailremote).

Un navigateur Chromium reçoit une mire animée H.264 et échange un ping avec le moteur via un relais TURN local. La console affiche les statistiques WebRTC observées. Le navigateur, le relais et le moteur doivent tourner sur la **même machine Linux**. Le test ne lit ni écran, ni clavier, ni souris.

![Console du laboratoire pendant un essai](docs/weremote-clair.png)

[Voir le mode sombre](docs/weremote-sombre.png) · [Architecture et contrat](docs/architecture.md) · [Pilote entre deux réseaux](infrastructure/README.md)

## Essayer la liaison

Environnement testé sur Linux x86-64 avec Go 1.24 ou ultérieur, Git, Make, GCC et GNU ld, CMake 3.16+, en-têtes OpenSSL 3, FFmpeg avec libx264 et Chromium compatible H.264. La première compilation télécharge les modules Go et la révision Git de TailRemote. Le laboratoire ne nécessite aucun compte Tailscale ni VPS.

```sh
git clone https://github.com/weaccess/weremote.git
cd weremote
make lab
```

Ouvrir dans Chromium le lien privé affiché dans le terminal. Cliquer sur **Lancer le test**. Le passage à **Connecté** exige une paire ICE via TURN/TCP puis UDP, DTLS établi, au moins dix images H.264 décodées, deux canaux ouverts et une réponse au ping.

Le lien contient un secret temporaire propre au processus. Il disparaît de la barre d’adresse. Pour recharger la page, reprendre le lien du terminal. Fermer la session avec **Arrêter le test** puis le serveur avec Ctrl+C. La réservation expire automatiquement au bout de 60 secondes.

## Vérifier une modification

```sh
make test                         # analyse Go et tests avec détection des accès concurrents
python3 -m venv .venv
. .venv/bin/activate
python3 -m pip install -r tests/requirements.txt
make check                        # tests Go, Chromium et tests natifs TailRTC
RUNS=10 CHECK_EXPIRY=1 make e2e   # répétitions et expiration sans intervention du navigateur
```

Si Chromium est installé ailleurs, définir la variable `CHROMIUM` avec le chemin de son exécutable. Pour utiliser un miroir déjà présent, lancer `make check TAILREMOTE_REPO=/chemin/absolu/vers/tailremote`. La révision doit être disponible. Les fichiers générés restent dans `.build/`.

## Périmètre et licences

Le laboratoire expose un seul poste synthétique et une identité locale. Les comptes, l’annuaire durable, Headscale, le DERP privé et la prise en main d’un poste réel restent à réaliser. Conserver les restrictions de boucle locale. Ne pas publier ce service sur Internet.

TailRTC et le module web de négociation proviennent de [TailRemote v2.3.2 par Lewis Orton](https://github.com/LewisOrton/tailremote/tree/38c2dde9fd7676e7f7ddf83206569d984089899f), sous [AGPL-3.0](https://github.com/LewisOrton/tailremote/blob/38c2dde9fd7676e7f7ddf83206569d984089899f/LICENSE). La compilation extrait les sources dans `.build/src-<révision>/` et copie la licence à côté de l’exécutable. Le relais utilise [Pion TURN](https://github.com/pion/turn) sous licence MIT. Avant diffusion, déterminer les obligations de fourniture du code source de l’ensemble et les conditions de distribution des dépendances.
