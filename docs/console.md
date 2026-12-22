# Console WeRemote

Le [pilote HTTPS sur une IP](port-partage.md) remplace l’adresse locale et les tunnels SSH par `https://console.weaccess.pro`.

Après la [mise à jour du contrôleur et du tunnel SSH](controle.md), ouvrir la console locale sur http://localhost:28788/ et [créer son compte ou se connecter](comptes.md). Chaque adresse e-mail vérifiée appartient à une seule organisation. Le propriétaire gère les accès depuis **Utilisateurs**. Le navigateur conserve le thème et un cookie de session valable quatre heures. Les fiches et les favoris sont partagés entre les administrateurs de la même organisation.

## Parc

- Dans **Sites et groupes** ou **Modifier la fiche**, choisir un poste et renseigner son alias, son site et son groupe. Reprendre une valeur proposée pour réutiliser un site. Effacer le champ pour retirer l’affectation. Le nom Windows et l’identifiant d’inscription restent inchangés.
- L’étoile ajoute ou retire un favori. La recherche porte sur le nom Windows, l’alias, le site, le groupe et l’identifiant. La touche `/` place le curseur dans la recherche. Cliquer sur **Poste** pour inverser le tri.
- **En ligne** indique une présence récente. **Se connecter** demande le partage du bureau quand le poste le propose. Si un mot de passe permanent est activé, la fiche offre aussi **Mot de passe**. Un **Test d’accord** n’ouvre aucune vidéo.
- **Sessions actives** liste les demandes et accords en cours. **Historique** montre les 100 dernières ouvertures du relais pour l’organisation, ou pour le poste depuis **Dernières interventions**. Chaque ligne commence à l’ouverture du relais, avant la première image. Une interruption brutale du contrôleur peut laisser une fin inconnue. Cet historique débute avec cette version. Les heures de début et de fin sont conservées en base sans purge automatique. Aucun contenu du bureau ni du presse-papiers n’est archivé.
- Chaque nouvelle intervention indique l’identifiant du compte utilisé. Les anciennes lignes restent sans identifiant. Le contrôleur accepte une seule prise en main simultanée.

## Évolution prévue pour « Ajouter un poste »

Lors de la création d’une invitation, permettre de renseigner **alias, site et groupe** dans cette même fenêtre. Les champs seront facultatifs. Proposer les sites de l’organisation et les groupes du site choisi, avec saisie libre pour en créer. Conserver le nom Windows d’origine à côté de l’alias.

Associer ces valeurs à l’invitation côté serveur et les appliquer à l’inscription effective du poste. Une invitation expirée ou annulée ne doit créer aucune fiche. Vérifier le périmètre des techniciens dès l’apparition du poste. En attendant cette évolution, utiliser **Modifier la fiche** après l’inscription.

## Exécutable Windows

**Déploiement** et **Ajouter un poste** permettent de récupérer le même exécutable autonome Windows x64, compilé depuis la branche `weremote`. Il ne contient aucun secret d’inscription. La console affiche et vérifie son SHA-256 avant téléchargement. Ce pilote n’est pas signé Authenticode. Vérifier la provenance du fichier avant de l’exécuter et respecter les politiques de sécurité du poste.

Quitter les anciennes instances par le menu de chaque icône avant de lancer le nouveau fichier. Le bouton **×** masque la fenêtre pendant un partage. Le menu de l’icône unique permet de rouvrir le panneau, d’arrêter le partage ou de quitter. Une sortie complète met le poste hors ligne jusqu’au lancement suivant. Le profil Windows conserve la clé d’inscription et l’identifiant du mot de passe autorisé. Le client ne démarre aucun service local Tailscale ou LAN/VPN.

## Mettre à jour le paquet embarqué

Après une compilation Windows réussie, télécharger l’artefact externe `tailremote-weremote-windows-x64-unsigned` du workflow GitHub Actions et relever son champ `digest` dans les métadonnées GitHub. Depuis la racine du dépôt, utiliser le ZIP externe contenant `build.json`.

```bash
python3 integrations/tailremote/package_console.py "$ARTIFACT_ZIP" "$ARTIFACT_DIGEST"
make test
```

Le script vérifie l’empreinte de l’artefact, la source, la révision épinglée, le ZIP interne et la licence. Versionner ensemble `TailRemote.exe`, `windows.json` et les notices dans `cmd/directory/web`. Le serveur intègre ces fichiers à la compilation pour les déploiements sur site sans accès à GitHub. L’exécutable est servi par la console authentifiée, jamais par le port public des agents.
