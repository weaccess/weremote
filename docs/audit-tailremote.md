# Audit d’intégration de TailRemote

Voir le [suivi automatique des versions stables](suivi-tailremote.md), la [fusion de TailRemote 2.6.2](tailremote-2.6.2.md), les [tests TailVision de la 2.6.1](tailremote-2.6.1.md) et les fusions [2.5.1](tailremote-2.5.1.md) et [2.4.0](tailremote-2.4.0.md).

**Décision** — Conserver l’hôte natif de TailRemote, son lecteur et TailRTC. La [compilation Windows de référence](windows-natif.md) teste les sources officielles avant adaptation. Développer dans WeRemote l’identité des postes, les autorisations et le transport sortant. Garder l’ancien pilote Headscale uniquement comme référence pendant les essais.

Référence auditée [LewisOrton/tailremote, v2.3.2](https://github.com/LewisOrton/tailremote/tree/38c2dde9fd7676e7f7ddf83206569d984089899f), commit `38c2dde9fd7676e7f7ddf83206569d984089899f`. La branche officielle `main` et la révision épinglée dans WeRemote coïncidaient lors du contrôle. L’examen couvre le code des transports et les points d’intégration, avec essais du moteur sous Linux. Il ne couvre ni l’exécution des hôtes natifs ni un audit de sécurité exhaustif.

## Où intervient réellement Tailscale ?

Les chemins ci-dessous sont relatifs à la révision officielle.

| Composant | Constat dans les sources | Conséquence pour WeRemote |
|---|---|---|
| Démarrage Windows | `windows/host/Host.cpp` charge le réseau, configure Serve et enregistre l’authentification. `Tailnet.cpp` lit le nom DNS, les IP, les domaines de certificats et les pairs. `Tailnet.h` publie le service local sur HTTPS 7443. | L’hôte livré suppose une infrastructure de confiance. Retirer le client rompt aussi l’identification des pairs. |
| Autorisation Windows | `windows/host/HostAuth.cpp` vérifie origine, provenance du proxy et pair du réseau. `HostSessionRoutes.cpp` distingue les requêtes locales et vérifie le propriétaire de la session. | Le mode direct peut écouter sur toutes les interfaces. Ne pas l’exposer, simuler les en-têtes de Serve ou publier l’API native derrière un proxy. |
| Capture et vidéo | `windows/host/rtc/Session.cpp` configure le filtre Tailscale selon le mode et l’adresse, relie les callbacks et négocie le codec. `windows/host/media/Desktop.h` et `Encoder.h` dépendent des API graphiques Windows. | Évaluer un adaptateur dans la session interactive de l’utilisateur. La capture, l’encodage matériel et les changements de session Windows restent à tester. |
| Moteur | `tailrtc/include/tailrtc.h` expose le filtre optionnel, le traitement de l’offre et l’envoi vidéo. `tailrtc/src/sdp_answer.c` annonce un candidat UDP de type host. `tailrtc_transport.c` apprend l’adresse du pair lors des contrôles ICE. | Le moteur fonctionne sur la boucle locale sans Tailscale. Cette version ne fournit pas de client TURN pour l’agent. Ajouter un serveur STUN côté navigateur ne suffit pas pour garantir la traversée des NAT. |
| Sécurité WebRTC | `tailrtc/src/dtls_openssl.c` et `dtls.c` comparent l’empreinte du certificat DTLS à celle reçue par SDP. | Préserver ces empreintes. L’authenticité de la signalisation reste essentielle. |
| Navigateur | `web/session.js` crée une connexion sans serveur ICE, ouvre les canaux input et mouse et soumet une offre HTTP à l’hôte. `web/codec.js` gère les préférences vidéo. | Réutiliser le module de codecs. Fournir l’offre et les identifiants TURN depuis la réservation WeRemote. |
| Autres hôtes | `linux/src/host/tr_host.c` actualise le réseau. `macos/Sources/TailRemote/TailscaleProxyPeer.swift` vérifie l’identité du proxy. | Même séparation à étudier sur chaque plateforme. Aucune compatibilité native déduite des essais Linux sur mire. |

## Première architecture testée

1. Un agent établit une connexion WebSocket sortante authentifiée par les deux pairs en TLS 1.3. L’agent et le serveur possèdent chacun une clé distincte. Un échange offre/réponse consomme cette connexion.
2. La console réserve une session de 60 secondes. Le navigateur doit passer par TURN sur TCP. Le relais Pion et la passerelle UDP fonctionnent dans le conteneur serveur.
3. Une sonde liée au moteur officiel répond dans le conteneur agent. L’adaptateur remplace dans la réponse SDP le port local de la sonde par celui de la passerelle, en conservant les paramètres ICE et l’empreinte DTLS. Les deux boucles locales appartiennent à deux espaces réseau distincts.
4. La passerelle accepte les datagrammes de l’allocation TURN de la réservation. Chaque message binaire WSS transporte un datagramme WebRTC. L’agent ne peut viser que le port local de la sonde. Le serveur relaie les paquets sans décoder la vidéo. À la coupure, la sonde s’arrête et l’agent se reconnecte pour une nouvelle réservation.

Ce choix permet de tester d’abord le trajet relayé face à un réseau privé sans UDP sortant. Le navigateur et TailRTC négocient DTLS, SRTP pour la vidéo et SCTP sur DTLS pour les données. Le serveur distribue la console et assure la signalisation. Il reste dans le périmètre de confiance. Un serveur compromis pourrait remplacer une empreinte ou le code du navigateur. Le prototype ne garantit donc pas la confidentialité face à ce scénario.

Le relais systématique consomme de la bande passante serveur et TCP peut accroître la latence en cas de perte. Avec dix sessions à 4 Mbit/s chacune, prévoir environ 40 Mbit/s reçus et 40 Mbit/s émis pour la seule vidéo. Mesurer les sessions simultanées et le débit réel avant de dimensionner un parc de cent postes.

## Extension Windows du pilote

Le [paquet pour Windows x64](wan.md) utilise le même adaptateur et le moteur officiel épinglé, compilé avec MinGW et OpenSSL statique. Le fichier `integrations/tailremote/native/loopback_windows.h` limite les sockets de test à la boucle locale pendant la compilation. Le client Go génère une clé locale et ne connaît que le serveur dont le certificat est inclus dans le ZIP. Les exécutables ont été essayés sous Wine 12 avec Chromium et un client WebRTC H.265. Après chaque mise à jour de la révision, reconstruire le paquet avec `./wan.sh prepare` et rejouer le test Windows en complément du laboratoire natif.

## Critères pour la suite

- **Réseaux distincts** — Tester le transport sortant sur TCP 443 depuis deux accès Internet, puis derrière CGNAT, double NAT et pare-feu bloquant UDP. Mesurer délai de connexion, latence, pertes, débit et reprise. Les proxys bloquant WebSocket ou interceptant TLS peuvent empêcher la connexion. Conserver la vérification des certificats en cas d’échec.
- **Confiance** — Avant accès à un bureau réel, prévoir enrôlement à usage unique, clé générée sur chaque poste, rotation et révocation, authentification forte de l’opérateur, droits vérifiés par organisation et poste, journal des sessions et approbation visible. Lier l’identité des participants, la réservation et les empreintes DTLS par une vérification indépendante de la signalisation. Étudier un client administrateur signé si le serveur doit être exclu de la confiance.
- **Windows 10** — Commencer par une mire sur l’agent natif, puis une prévisualisation consentie en lecture seule. Garder les entrées, fichiers et presse-papiers désactivés tant que leurs autorisations propres ne sont pas définies.
- **Passage à l’échelle** — Remplacer la place unique par des connexions indexées par organisation et appareil, avec quotas et isolation testée. Évaluer une voie directe ICE pour les réseaux compatibles, en gardant la voie relayée.
- **Distribution** — Conserver les mentions et la licence AGPL-3.0. Examiner les obligations de mise à disposition du code source correspondant pour les versions hébergée et distribuée avant diffusion.

## Suivre la branche officielle

Le dépôt WeRemote contient l’adaptateur dans `integrations/tailremote/`. La compilation de la mire extrait uniquement `tailrtc/`, `web/codec.js` et `LICENSE` à la révision de `integrations/tailremote/revision`. Le [suivi quotidien](suivi-tailremote.md) travaille sur les versions stables. Les commandes ci-dessous permettent aussi d’examiner la branche de développement.

Avec les [prérequis du laboratoire natif](laboratoires.md#démarrer-sans-docker), installer aussi les dépendances Python de test et lancer les commandes suivantes.

```sh
make upstream-status
make upstream-check
```

La première commande compare le SHA de la branche officielle au SHA épinglé et retourne un échec en cas d’écart ou d’indisponibilité. La seconde teste par défaut le SHA épinglé depuis le dépôt officiel, dans un répertoire séparé. Pour évaluer une nouvelle version, relire les changements puis passer son SHA complet à `make upstream-check UPSTREAM_REV=<sha>`. La cible compile et exécute du code de cette révision. Utiliser un environnement de test isolé.

Après les tests Go, Chromium local et CTest, synchroniser le miroir avec la révision retenue, modifier le fichier de révision dans une branche de validation et rejouer le [test autonome](autonome.md). Revoir en particulier les candidats SDP, la vérification DTLS, les canaux et le décodage. Conserver la dernière révision validée si un contrôle échoue.
