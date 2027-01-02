# TailRemote 2.6.2 dans WeRemote Windows

Le client WeRemote **2.6.75** intègre les 19 commits de [TailRemote 2.6.2](https://github.com/LewisOrton/tailremote/releases/tag/v2.6.2) depuis la 2.6.1. Les deux numéros sont distincts. La troisième partie du numéro WeRemote correspond à la compilation du MSI et de l’EXE.

## Changements pour les postes Windows

- **NVIDIA**. Si Windows ne parvient pas à initialiser l’encodeur matériel H.264 ou H.265 par la voie habituelle, le client essaie une seconde méthode d’activation.
- **AMD**. Le débit variable vise à réduire le trafic quand le bureau reste immobile.
- **Son du poste**. La capture audio Windows démarre de façon asynchrone. WeRemote l’active toujours sur demande, après autorisation. Le gain éventuel sur le délai de première image reste à mesurer sur le poste concerné.

La fusion a nécessité de résoudre deux conflits dans `Session.h` et `Session.cpp`. Le nouveau protocole tactile de TailRemote reste réservé à son lecteur natif. Le lecteur WeRemote négocie les commandes souris et clavier habituelles, conserve ses commandes de session et vérifie que l’écran est encore verrouillé avant de transmettre les entrées au service de déverrouillage. Les connexions passent toujours par le relais WeRemote. Les quatre modules Web repris par la console sont identiques dans les deux versions de TailRemote.

## Essai recommandé sur un PC pilote

1. Mettre à jour la console et le client depuis **Déploiement → Windows**. Vérifier la version dans le parc et la conservation de la fiche du poste.
2. Ouvrir une session autorisée. Dans **Affichage → Qualité vidéo**, passer de **Définition native** à **Économique**, puis à **Automatique**. Vérifier l’échelle, le moniteur choisi et la continuité de la prise en main. Comparer les modes [TailVision](tailremote-2.6.1.md#essai-sur-un-poste-pilote).
3. Relever le codec, la définition, le délai de première image et le débit, d’abord sur un bureau immobile, puis pendant un défilement. Refaire le test sur le même poste et le même réseau pour comparer les versions.
4. Si les options sont autorisées, activer et couper le son, puis vérifier un transfert de texte. Avec le service MSI configuré, vérifier le retour au bureau après le déverrouillage. Le son et le presse-papiers restent indisponibles sur l’écran verrouillé.

[Révision officielle](../integrations/tailremote/revision) · [Fusion Windows](https://github.com/weaccess/tailremote/commit/1c45009b796fa0e0ef5b7bc26215a3b7e1021d3e) · [Suivi des prochaines versions](suivi-tailremote.md) · [Commandes du lecteur](controle.md#qualité-et-commandes-du-lecteur)
