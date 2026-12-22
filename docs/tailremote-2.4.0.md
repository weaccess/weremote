# Intégration de TailRemote 2.4.0

La [fusion dans la branche WeRemote](https://github.com/weaccess/tailremote/commit/42763b65ba335f774fbb293c595c84e0604de547) conserve le démarrage du client portable, son identité locale et les commandes de la console. Le contrôleur utilise les mêmes routes et le même schéma de base de données.

Cette note décrit la fusion initiale. La [révision suivante du client Windows](https://github.com/weaccess/tailremote/commit/e0192826e5d128135045e7b421f95e3fb98fea3a) ajoute le [pilote du service](windows-service.md). Cette première version utilisait une invitation dédiée. La [version à fiche unique](https://github.com/weaccess/tailremote/commit/a74a5c2353209e3445864f07128cb233055f40f8) remplace ce mécanisme par une association locale.

## Périmètre vérifié

| Source | Révision |
| --- | --- |
| Base commune 2.3.2 | [38c2dde](https://github.com/LewisOrton/tailremote/commit/38c2dde9fd7676e7f7ddf83206569d984089899f) |
| Client pilote avant fusion | [a2aa727](https://github.com/weaccess/tailremote/commit/a2aa727b1381ae37a8fe87238e2438c734bbdf83) |
| [Version officielle du 21 décembre](https://github.com/LewisOrton/tailremote/releases/tag/v2.4.0) | [b75aa68](https://github.com/LewisOrton/tailremote/tree/b75aa6816339f813523d1e7cfd919dca2cec2ce3) |

La simulation avec `git merge-tree` compte 103 nouveaux commits officiels et 304 fichiers modifiés, dont 58 sous Windows. Sur les 28 fichiers du fork modifiés depuis la base commune, sept ont également changé en amont. Git combine automatiquement les changements de CMake, `Tailnet.h`, `Session.h`, `PanelDraw.cpp` et `PanelInternal.h`.

## Résolution des deux conflits

- **windows/tests/test_capture_fit.cpp** — Conserver le test du profil vidéo WeRemote et les nouveaux tests de conversion BGRA vers NV12. Les deux séries occupent le même emplacement dans le fichier. Les appels dans `main` se combinent automatiquement.
- **windows/host/rtc/Session.cpp** — La version officielle remplace les anciennes entrées JSON par des messages binaires. Les commandes de souris et de clavier de la console utilisent déjà les types 1 à 6. Pour une session WeRemote, conserver ces six types, le traitement limité des demandes d’image clé et le routage des messages `wr:` vers le gestionnaire qui vérifie les permissions locales. Ignorer les autres commandes, notamment la séquence de sécurité Windows. Réserver les types 7 et 8 (texte et zoom) à une évolution explicitement testée. Conserver le comportement officiel pour les autres sessions. Choisir en bloc une des deux versions du fichier ferait perdre une partie de ces comportements.

## Apports et limites

- **Windows** — Rendu logiciel de secours pour les panneaux blancs, amélioration de la capture sous Windows 10, corrections de l’icône de notification et de la conversion vidéo. Le correctif de capture sous le compte SYSTEM concerne le service installé. Le client portable WeRemote conserve ses limites à l’écran de verrouillage.
- **Réseau** — Le mode direct officiel s’active par défaut en l’absence de Tailscale et annonce le service par mDNS. Le client conserve le point d’entrée `host/weremote/Main.cpp`. Vérifier sur Windows sans Tailscale que les sessions utilisent uniquement l’annuaire et le relais prévus, sans serveur LAN ni annonce mDNS.
- **Console** — Le lecteur embarque les modules de codecs et de saisie de la version 2.4.0. Les gestes mobiles et les nouveaux paquets Linux nécessitent une intégration séparée.
- **Mises à jour** — Les corrections du programme de mise à jour officiel ne fournissent ni signature pour le fork ni canal de distribution WeRemote. Conserver le [circuit de publication WeRemote](mises-a-jour.md).

## Validation

- La [compilation Windows x64](https://github.com/weaccess/weremote/actions/runs/51046765468) a réussi pour les deux éditions. Les 17 tests natifs de l’édition WeRemote passent. Le scénario graphique vérifie notamment le démarrage facultatif, la reprise après redémarrage, la fermeture du panneau et l’absence de serveur TCP à deux moments du test.
- La fusion initiale a livré la version portable non signée 2.4.0, révision `42763b65`. La recette compare l’empreinte du fichier téléchargé à celle du manifeste et la révision à celle épinglée dans le dépôt.

- Les neuf tests CTest de TailRTC 2.4.0 passent sous Linux. La sonde WeRemote compile sans modification et établit deux sessions H.264 dans Chromium via TURN/TCP avec DTLS et échange de données.
- Avec cette sonde et la console actuelle sur le port TLS partagé, les tests Chromium couvrent le flux vidéo, le clavier, la souris, le presse-papiers texte, la sélection d’écran simulée et la mise à l’échelle. La vidéo continue au-delà de 60 secondes. Le test utilise une mire et des réponses de poste simulées.
- Les 640 vérifications de capture passent après combinaison des tests C++. Un essai local du gestionnaire de messages avec dépendances simulées confirme la séparation entre les commandes WeRemote et les commandes natives.
- Les 27 tests JavaScript de TailRemote passent sur les modules `codec.js` et `input-sender.js` servis par la console. Ils vérifient notamment la négociation H.265, le profil H.264, Opus et l’ordre des entrées.
- Avec la sonde 2.3.2, le lecteur 2.4.0 passe le test de session par mot de passe, y compris les entrées, la mise à l’échelle et le maintien du presse-papiers désactivé. Les deux sondes sélectionnent H.265 sur une offre mixte et H.264 sur une offre limitée à ce codec.

## Vérification sur un poste pilote

1. Terminer les sessions actives, sauvegarder la configuration et la base, puis [mettre à jour le contrôleur](controle.md#mettre-à-jour-le-contrôleur-existant).
2. Sur un poste resté en 2.3.2, vérifier une première connexion. Garder une copie de l’ancien fichier et un moyen d’accès local.
3. Depuis **Déploiement**, [remplacer le client](mises-a-jour.md#remplacer-le-client-portable) et conserver le même profil Windows. Vérifier la révision dans la fiche après la reprise de la disponibilité.
4. Tester une demande par code, la réduction du panneau, le changement de moniteur, le plein écran, le son et le presse-papiers après autorisation. Vérifier le codec indiqué dans le lecteur. La validation H.265 matérielle nécessite un encodeur et un décodeur compatibles.
5. Pour les postes déjà configurés, vérifier également la reprise après ouverture de session et l’accès par mot de passe. Sans consentement ponctuel, le son et le presse-papiers doivent rester désactivés.
