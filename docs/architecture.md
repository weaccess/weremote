# Architecture du laboratoire local

Pour le parcours actuel avec agent séparé, voir [l’architecture autonome](audit-tailremote.md) et [la procédure de test](autonome.md).

Le premier parcours relie la console au moteur officiel sur une seule machine. En mode natif, le serveur Go écoute sur un port aléatoire de 127.0.0.1. En mode [Docker Compose](compose.md), Docker publie deux ports TCP fixes sur la boucle locale de l’hôte et le trafic UDP reste dans le conteneur. Chaque réservation possède son propre relais et, après négociation, son propre processus de test.

```mermaid
sequenceDiagram
    participant B as Chromium
    participant A as API WeRemote
    participant R as Relais TURN
    participant T as Sonde TailRTC
    B->>A: POST /api/session
    A->>R: Ouverture avec identifiants éphémères
    A-->>B: Réservation et configuration ICE
    B->>A: PUT /api/session avec offre SDP
    A->>T: Offre sans adresse de pair
    T-->>A: Réponse avec port UDP local
    A->>R: Autoriser ce port uniquement
    A-->>B: Réponse SDP
    B->>R: TURN sur TCP
    R->>T: UDP sur la boucle locale
    B->>A: DELETE /api/session
    A->>R: Fermer les connexions actives
    A->>T: Arrêter la sonde
```

| Composant | Rôle actuel |
| --- | --- |
| `cmd/weremote` | Démarrage, secret éphémère, arrêt et fermeture des ressources |
| `console` | Interface française embarquée, thèmes, négociation et mesures issues de getStats |
| `api` | Contrôle d’origine, réservation exclusive en mémoire et expiration |
| `agent` | Cycle de vie du poste synthétique, sans service installé |
| `integrations/tailremote` | Révision du moteur, vérification des adresses SDP et sonde C |
| `gateway` | Relais TURN par réservation et filtrage des paquets UDP dans les deux sens |

## Contrat local

Les trois opérations sur `/api/session` exigent l’origine HTTP exacte et un jeton Bearer propre au processus. La console lit le fragment de l’URL puis l’efface. Les réponses ne sont pas mises en cache. Ne pas journaliser URL privée, SDP, en-têtes d’autorisation ou identifiants TURN.

| Méthode | Entrée | Succès |
| --- | --- | --- |
| POST | Aucune cible fournie par le navigateur | 201 avec `id`, `ice` et `expires` |
| PUT | `X-WeRemote-Session` et offre `application/sdp` de 65 535 octets au maximum | 200 avec réponse SDP |
| DELETE | `X-WeRemote-Session` | 204 après fermeture locale |

Une seconde réservation ou négociation renvoie 409. Une réservation inconnue ou expirée renvoie 404. L’API refuse les offres contenant des adresses candidates. Le navigateur initie les contrôles ICE depuis le relais. Seule la réponse native peut désigner le port de la sonde. Un mécanisme de liaison propre au binaire de test contraint les sockets du moteur à la boucle locale IPv4.

Le serveur conserve la réservation jusqu’à la fermeture du relais et du processus. Un ancien minuteur ne peut pas libérer la réservation suivante. L’agent ferme sa sonde si la négociation échoue. La sonde possède en plus une limite de durée indépendante.

## Suivi du projet officiel

Le [suivi automatique](suivi-tailremote.md) compare chaque jour les publications stables à la révision intégrée. Pour une intégration manuelle, suivre ces étapes.

1. Vérifier la révision et les notes de version de LewisOrton/tailremote. Fusionner dans une branche de test à partir de `weaccess/tailremote:weremote`.
2. Renseigner les SHA complets dans `integrations/tailremote/revision` et `integrations/tailremote/windows-revision`. Actualiser les modules Web et les références de licence. [Compiler, tester et importer les paquets Windows](mises-a-jour.md).
3. Rejouer `make check`, les répétitions et l’expiration. Reconstruire l’image puis lancer `python3 tests/connectivity.py --compose`. Examiner les changements dans la négociation H.265 et le repli H.264, les canaux, les adresses annoncées et la fermeture.
4. Si nécessaire, revenir au commit WeRemote précédent et reconstruire. Le SHA détermine le répertoire source et le répertoire CMake.

Le banc compile le moteur et charge le module officiel `web/codec.js`. Il ne lance pas le service hôte de Windows et ne valide pas ses routes HTTP. La séparation des clés en mémoire par organisation et poste ne démontre pas l’étanchéité réseau d’un déploiement multi-tenant.
