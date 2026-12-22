# Faisabilité de la fusion de TailRemote 2.4.0

**Avis du 22 décembre 2026** — Fusion réalisable sur une branche de validation. Deux conflits localisés demandent une intervention. Le principal risque concerne le traitement des commandes reçues pendant une prise en main.

## Périmètre vérifié

| Source | Révision |
| --- | --- |
| Base commune 2.3.2 | [38c2dde](https://github.com/LewisOrton/tailremote/commit/38c2dde9fd7676e7f7ddf83206569d984089899f) |
| Client pilote WeRemote | [a2aa727](https://github.com/weaccess/tailremote/commit/a2aa727b1381ae37a8fe87238e2438c734bbdf83) |
| [Version officielle du 21 décembre](https://github.com/LewisOrton/tailremote/releases/tag/v2.4.0) | [b75aa68](https://github.com/LewisOrton/tailremote/tree/b75aa6816339f813523d1e7cfd919dca2cec2ce3) |

La simulation avec `git merge-tree` compte 103 nouveaux commits officiels et 304 fichiers modifiés, dont 58 sous Windows. Sur les 28 fichiers du fork modifiés depuis la base commune, sept ont également changé en amont. Git combine automatiquement les changements de CMake, `Tailnet.h`, `Session.h`, `PanelDraw.cpp` et `PanelInternal.h`.

## Deux conflits

- **windows/tests/test_capture_fit.cpp** — Conserver le test du profil vidéo WeRemote et les nouveaux tests de conversion BGRA vers NV12. Les deux séries occupent le même emplacement dans le fichier. Les appels dans `main` se combinent automatiquement.
- **windows/host/rtc/Session.cpp** — La version officielle remplace les anciennes entrées JSON par des messages binaires. Les commandes de souris et de clavier de la console utilisent déjà les types 1 à 6. Pour une session WeRemote, conserver ces six types, le traitement limité des demandes d’image clé et le routage des messages `wr:` vers le gestionnaire qui vérifie les permissions locales. Ignorer les autres commandes, notamment la séquence de sécurité Windows. Réserver les types 7 et 8 (texte et zoom) à une évolution explicitement testée. Conserver le comportement officiel pour les autres sessions. Choisir en bloc une des deux versions du fichier ferait perdre une partie de ces comportements.

## Apports et limites

- **Windows** — Rendu logiciel de secours pour les panneaux blancs, amélioration de la capture sous Windows 10, corrections de l’icône de notification et de la conversion vidéo. Le correctif de capture sous le compte SYSTEM concerne le service installé. Le client portable WeRemote conserve ses limites à l’écran de verrouillage.
- **Réseau** — Le mode direct officiel s’active par défaut en l’absence de Tailscale et annonce le service par mDNS. La simulation conserve le point d’entrée `host/weremote/Main.cpp`. Vérifier sur Windows sans Tailscale que les sessions utilisent uniquement l’annuaire et le relais prévus, sans serveur LAN ni annonce mDNS.
- **Console** — Les modules officiels de codecs et d’entrées évoluent séparément des copies intégrées dans `cmd/directory/web`. Tester d’abord la compatibilité avec les anciens postes. Les améliorations pour Safari, les gestes mobiles et les nouveaux paquets Linux nécessitent une intégration propre à WeRemote.
- **Mises à jour** — Les corrections du programme de mise à jour officiel ne fournissent ni signature pour le fork ni canal de distribution WeRemote. Conserver le [circuit de publication WeRemote](mises-a-jour.md).

## Essais isolés

- Les neuf tests CTest de TailRTC 2.4.0 passent sous Linux. La sonde WeRemote compile sans modification et établit deux sessions H.264 dans Chromium via TURN/TCP avec DTLS et échange de données.
- Avec cette sonde et la console actuelle sur le port TLS partagé, les tests Chromium couvrent le flux vidéo, le clavier, la souris, le presse-papiers texte, la sélection d’écran simulée et la mise à l’échelle. Le test utilise une mire et des réponses de poste simulées.
- Les 640 vérifications de capture passent après combinaison des tests C++. Un essai local du gestionnaire de messages avec dépendances simulées confirme la séparation entre les commandes WeRemote et les commandes natives.

## Avant adoption

Compiler les deux éditions sur Windows en suivant [la procédure de validation](windows-natif.md). Vérifier sur WIN10-TEST l’inscription existante, la reprise après ouverture de session, les autorisations, la fermeture dans la zone de notification, le changement de moniteur, le son, le presse-papiers et le H.265 avec repli H.264. Tester un parc mixte 2.3.2 et 2.4.0 avant de remplacer le paquet embarqué. Aucun binaire Windows fusionné n’a été publié lors de cette étude.
