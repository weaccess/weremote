# Domaines de messagerie temporaire

La console embarque [disposable-email-domains](https://github.com/disposable-email-domains/disposable-email-domains/tree/8c5201f8718be298ad0de1410c1bbd24cb160e0a), sous [CC0 1.0](LICENSE.txt). Le fichier contient 12 696 domaines. Le contrôleur ne consulte aucun fournisseur pendant les inscriptions.

Pour actualiser la liste, sélectionner une révision du projet source, examiner les domaines ajoutés et supprimés, puis remplacer `disposable_email_blocklist.conf` par le fichier de cette révision. Mettre à jour le lien, le nombre de domaines et les tests des fournisseurs autorisés. Depuis la racine du dépôt, lancer `go test ./cmd/directory -run Disposable` avant de reconstruire le contrôleur.

En cas de faux positif confirmé, retirer le domaine responsable, vérifier également les domaines parents puis reconstruire. Les modifications au fichier installé sur le VPS ne sont prises en compte qu’après recompilation.
