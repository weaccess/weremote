# Mise à jour du client WeRemote

## Pilote actuel

Dans **Déploiement**, relever la version de TailRemote et les huit premiers caractères de la révision WeRemote proposée par le contrôleur. Deux versions de WeRemote peuvent avoir la même version de TailRemote.

Dans l’annuaire, ouvrir **Filtres → Client Windows** ou consulter la fiche du poste. La comparaison porte sur la révision complète du dernier client qui a contacté le contrôleur.

| État | Interprétation |
| --- | --- |
| Même révision | Le poste annonce la révision du paquet proposé. |
| Révision différente | Vérifier le paquet utilisé avant de le remplacer. La révision seule ne donne pas l’ordre des versions. |
| Révision inconnue | Le client ne communique pas encore sa révision. C’est notamment le cas des anciens clients. |

Cette déclaration est informative. Elle ne prouve ni l’intégrité du fichier lancé ni l’identité du poste. Les droits restent liés au certificat du poste et au compte de l’opérateur.

### Remplacer le client portable

1. Depuis le poste Windows, télécharger **TailRemote.exe** dans **Déploiement**. La console vérifie le SHA-256 du téléchargement. Pour un transfert séparé, comparer aussi le résultat de `Get-FileHash .\TailRemote.exe -Algorithm SHA256` à l’empreinte affichée. Le pilote reste non signé.
2. Prévoir un accès local. Terminer l’intervention et quitter WeRemote par son icône de notification. Fermer la fenêtre seule peut laisser le programme actif.
3. Conserver une copie de la version précédente. Remplacer le fichier au même emplacement et sous le même nom, puis le relancer avec le même profil Windows. Le certificat, l’autorisation par mot de passe et la préférence de démarrage sont conservés.
4. Si nécessaire, réactiver la disponibilité. Vérifier la révision dans la fiche après la prochaine présence. Si le nouveau client ne se connecte pas, le quitter et remettre la copie précédente.

## Déploiement automatique envisagé

Aucune installation automatique n’est activée. La prochaine étape nécessite une distribution signée et un agent installable.

- **Publication** — produire des paquets WeRemote signés Authenticode. Publier un manifeste signé avec un numéro de version croissant propre à WeRemote, le canal, la plateforme, la version minimale du contrôleur, l’empreinte du paquet et une date d’expiration. Séparer la clé de signature du contrôleur Web et prévoir sa rotation.
- **Distribution** — le client interroge son annuaire en HTTPS avec son certificat. Le contrôleur sur site peut importer les mêmes paquets hors ligne. Le client vérifie la signature avec une clé de confiance embarquée, l’éditeur, la version et l’empreinte. Refuser les versions anciennes, les manifestes expirés et les paquets modifiés. Le contrôleur ne peut pas fournir de commande arbitraire.
- **Pilotage** — autorisation explicite par organisation, choix d’un site ou d’un groupe pilote, puis déploiement par vagues avec pause et journal d’audit. Un technicien ne peut pas publier une version. Tester sur quelques postes avant d’étendre au parc.
- **Installation** — différer tant qu’une session ou une demande est active. Conserver la configuration et le certificat, vérifier le retour de la présence et restaurer le paquet local précédent en cas d’échec. Remonter le résultat au contrôleur. Tester aussi les interruptions réseau et les redémarrages en cours de mise à jour.
