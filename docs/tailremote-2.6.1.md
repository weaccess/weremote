# Tester TailVision avec WeRemote sous Windows

## Essai sur un poste pilote

1. Mettre à jour la console et le client Windows. Dans **Déploiement → Windows**, vérifier la version TailRemote indiquée. Ce protocole s’applique à la 2.6.1 et à la [2.6.2](tailremote-2.6.2.md). La version du MSI utilise le numéro de compilation en troisième position. Vérifier également la révision dans la fiche du poste.
2. Ouvrir une session autorisée. Avec WeRemote 2.6.72 ou version ultérieure, choisir **Affichage → Qualité vidéo → Définition native**, puis **Échelle → 100 % · Pixels réels**. Le panneau affiche la résolution reçue, le codec, le débit, la cadence et le temps avant la première image.
3. Dans **Affichage → TailVision**, commencer en **Standard**. Lire un texte fin, faire défiler la page et arrêter le défilement. Refaire le même essai en **Économie de données**, avec le même écran, la même échelle et le même codec. Observer le débit pendant le mouvement et le temps que met le texte à redevenir net.
4. Revenir à **Standard** pour retrouver le plafond du profil actif. Le changement s’applique à la session en cours. Une nouvelle session commence en mode standard.

| Réglage | Effet attendu |
|---|---|
| Standard | Le débit s’adapte à la connexion avec le plafond du profil actif. Les optimisations NVIDIA NVENC restent actives si l’encodeur les accepte. |
| Économie de données | Le poste recalcule le plafond à partir de la définition et de la cadence, avec un maximum de 3 Mbit/s. Une succession rapide d’images en mouvement réduit encore la cible. Le débit mesuré peut fluctuer, en particulier lors des images clés. |

Pour tester les changements de définition, garder TailVision en **Standard** et passer de **Définition native** à **Économique**, puis revenir à **Définition native** sans fermer la session. Sur un écran 4K avec un codec compatible, vérifier que la définition reçue descend à 1080p puis remonte à 4K. Sur un écran 1080p, seul le plafond de débit peut changer. Le profil **Économique** limite la vidéo à 1080p et 4 Mbit/s.

Le réglage TailVision pendant la session ajuste le débit sans demander une autre définition ni forcer un codec. H.265 reste prioritaire avec repli H.264. La netteté et la latence dépendent du pilote graphique, de l’encodeur et de la liaison.

Le sélecteur apparaît quand le client confirme sa prise en charge. Si le menu manque, vérifier la révision du poste, recharger la console et s’assurer que la variable de diagnostic `TAILREMOTE_TAILVISION` ne vaut pas `0` au lancement du processus. Une ancienne console peut toujours se connecter au nouveau client en mode standard.

## Périmètre de la fusion

La [2.6.0](https://github.com/LewisOrton/tailremote/releases/tag/v2.6.0) apporte TailVision, le repli de capture Windows Graphics Capture sous Windows 10 et la rotation des écrans DXGI. La [2.6.1](https://github.com/LewisOrton/tailremote/releases/tag/v2.6.1) ajoute notamment des corrections macOS. Le [code officiel retenu](https://github.com/LewisOrton/tailremote/commit/e2adb37a84fefba76d1cbda851d440095f51fbc1) représente 104 commits depuis la 2.5.1. Les révisions exactes sont enregistrées pour le [moteur officiel](../integrations/tailremote/revision) et le [client Windows WeRemote](../integrations/tailremote/windows-revision).

Les sept conflits concernaient la construction, la ligne de commande, la session, deux fichiers du panneau et deux suites de tests. La branche WeRemote garde son point d’entrée unique, le service de déverrouillage, les vérifications de session et les sockets du relais liées à la boucle locale. Le mode réseau direct, la découverte LAN et l’approbation par le panneau TailRemote restent hors du parcours WeRemote.

Le code Windows de cette version utilise les [réglages NVENC](https://github.com/LewisOrton/tailremote/blob/v2.6.1/windows/host/media/Encoder.cpp) et le [calcul de débit](https://github.com/LewisOrton/tailremote/blob/v2.6.1/shared/video_budget.h) de TailRemote. Le sélecteur WeRemote pilote ce dernier via la méthode native `Session::updateStream`. Il ne permet pas de désactiver les réglages matériels NVIDIA. Le poste envoie son mode effectif sur le canal de commandes de la session autorisée. Une erreur rétablit le dernier choix confirmé dans le lecteur.

Les tests Windows vérifient le plafond de la session locale et sa restauration. Le test `tailvision_contract` vérifie la bibliothèque de calcul. Le test navigateur utilise une mire et simule les réponses de l’interface de commande du poste. La comparaison visuelle sur un GPU physique complète ces tests.

Voir aussi les [commandes du lecteur](controle.md#qualité-et-commandes-du-lecteur), la [mise à jour Windows](mises-a-jour.md) et le [suivi des versions](suivi-tailremote.md).
