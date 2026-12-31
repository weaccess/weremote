# Fusion de TailRemote 2.5.1

La version [2.5.1](https://github.com/LewisOrton/tailremote/releases/tag/v2.5.1) inclut les 105 commits de la [2.5.0](https://github.com/LewisOrton/tailremote/releases/tag/v2.5.0) depuis la 2.4.0, puis 31 commits supplémentaires. Le tag annoté pointe vers [28e6ea6](https://github.com/LewisOrton/tailremote/commit/28e6ea60d7825843161a8447ddccc0a96d4c4b8b). La branche de développement officielle contient aussi des changements postérieurs à cette version. Ils restent hors de cette intégration.

Le [client WeRemote](https://github.com/weaccess/tailremote/commit/6400566508c4e333129c1c6064e2202d949da5f2) conserve l’historique des deux branches. Sur 398 fichiers modifiés en amont, 95 concernent Windows et 16 ont aussi été modifiés par WeRemote. La [fusion](https://github.com/weaccess/tailremote/commit/5a4faa8ef12c48e45ca6216783db6aa640cf9ff1) résout cinq conflits. Les corrections suivantes adaptent la négociation des adresses, confinent le relais et conservent les identifiants utilisés par les tests du panneau.

## Ce qui change

| Version | Intérêt pour WeRemote |
| --- | --- |
| 2.5.0 | Horloge audio WASAPI plus régulière, contrôles SCTP renforcés, corrections de capture et de gestion de session Windows. |
| 2.5.1 | Correction du démarrage de l’encodeur matériel Intel QSV en H.264, meilleure précision des temporisateurs Windows et réduction des délais du canal de données SCTP. |

Le panneau WeRemote reste le seul point d’entrée graphique. Les quatre conflits de panneau concernent le dessin, les identifiants, l’ordre de navigation et l’accessibilité. Les commandes de disponibilité, de démarrage et du service de verrouillage sont conservées. Les changements de découverte réseau de TailRemote ne doivent pas activer de serveur LAN.

Le cinquième conflit concerne la session WebRTC. La prise en main conserve les entrées clavier et souris de types 1 à 6, les messages WeRemote autorisés et la demande d’image clé. Les événements stylet, la détection du champ actif et la commande de séquence sécurisée de la version officielle restent hors du protocole WeRemote. Le contrôle de l’écran verrouillé s’applique aux images et aux entrées. Le nouveau paramètre de liste d’adresses de TailRemote contient uniquement la boucle locale IPv4 pour le relais WeRemote. Les deux sockets UDP sont liées à `127.0.0.1`. Un test du fork vérifie cette adresse avec `getsockname` côté TailRTC avant de tester la session DTLS.

Le lecteur embarque les modules officiels de codecs, saisie, sélection d’écran et presse-papiers. Le transfert reste limité au texte autorisé. Le choix reste H.265 avec repli H.264. Le HDR10 automatique du mode Maxxing de TailRemote suppose une négociation supplémentaire du profil Main10. Il n’est pas activé dans la console. L’APK Android utilise sa propre pile vidéo.

## Vérifications du projet officiel

Les [tests amont de cette révision](https://github.com/LewisOrton/tailremote/actions/runs/52005078065) ont réussi pour TailRTC, JavaScript et Linux. La tâche macOS `HostHTTPServerTests` a échoué. Le paquet Windows WeRemote n’utilise pas ce serveur macOS.

## Contrôles sur un poste pilote

1. Vérifier la révision du client dans la fiche après la mise à niveau du MSI. Vérifier la reprise de la disponibilité et les raccourcis avec le même profil utilisateur.
2. Tester la prise en main avec accord, le changement de moniteur, le plein écran, la réduction du panneau et l’arrêt local. Vérifier le refus du son et du texte sans autorisation, puis leur fonctionnement avec accord.
3. Vérifier une session par mot de passe et la reprise sur la même fiche après déverrouillage d’un poste déjà configuré.
4. Sur une machine Intel compatible, vérifier l’encodeur actif et le délai avant la première image. Contrôler le codec réellement reçu dans le navigateur, puis essayer un navigateur limité à H.264.

Voir aussi le [suivi des prochaines versions](suivi-tailremote.md) et les [mises à jour des clients](mises-a-jour.md).
