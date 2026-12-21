# Comptes et accès à la console

Les comptes et les organisations se créent dans le navigateur. Les commandes `directory.sh create` et `directory.sh rotate` ont été retirées. Chaque compte appartient à une seule organisation.

## Première connexion

Ouvrir [la console](http://localhost:28788/) dans Chrome ou Edge récent, avec le [tunnel du pilote](controle.md) actif. Utiliser **localhost** pour les clés d’accès. La console suit les préférences de langue du navigateur, avec le français et l’anglais disponibles et l’anglais par défaut.

1. Cliquer sur **Créer un compte**.
2. Pour **récupérer une organisation existante**, choisir **Invitation ou ancienne clé d’administration** et coller son ancienne clé. Le premier compte activé devient propriétaire. Pour rejoindre une équipe, choisir la même option avec l’invitation reçue. Pour un nouvel annuaire vide, choisir **Créer une organisation** et un nom disponible.
3. Choisir un identifiant individuel et cliquer sur **Configurer le second facteur**. Vérifier le nom de l’organisation affichée avant de continuer.
4. Scanner le QR avec une application d’authentification TOTP. Conserver une sauvegarde protégée du secret de récupération de l’application, séparément du mot de passe. Le QR et le secret permettent de générer les codes. Ne jamais les partager. Choisir un mot de passe unique de 14 caractères minimum et 72 octets maximum. Saisir le code à six chiffres et activer le compte dans les cinq minutes. En cas d’échec, recommencer avec le nouveau QR.
5. Contrôler les postes de l’organisation. Dans **Mon compte**, cliquer sur **Ajouter une clé d’accès** puis confirmer sur l’appareil.

L’ancienne clé d’administration permet de prendre possession de l’organisation jusqu’à la première activation. Effectuer cette migration en privé avec une personne habilitée. La validation consomme la clé, annule les anciens codes d’inscription de postes et interrompt les demandes en cours. Les postes et leurs certificats sont conservés. Le nom seul ne donne jamais accès à une organisation existante.

## Se connecter et gérer l’équipe

- Utiliser l’organisation, l’identifiant, le mot de passe et un code TOTP inédit. Si le code vient de servir, attendre le suivant. L’autre méthode est **Connexion par clé d’accès** avec vérification par l’appareil.
- Pour ajouter ou retirer des clés ou administrer l’équipe, se connecter depuis moins de cinq minutes avec le mot de passe et le code TOTP. L’activation initiale remplit cette condition. Après une connexion par clé d’accès, se déconnecter et utiliser le mot de passe et le code pour ces opérations.
- Le propriétaire ouvre **Mon compte → Inviter un administrateur**. Transmettre le code de façon confidentielle à la personne prévue. Il est valable 15 minutes et consommé une seule fois. Un nouveau code remplace le précédent. **Ajouter un poste** produit un autre code, réservé au client Windows.
- Les administrateurs invités peuvent gérer et contrôler tous les postes de leur organisation selon les autorisations du poste. Seul le propriétaire gère l’équipe. **Désactiver** est définitif. L’identifiant reste réservé. La désactivation ferme les sessions du membre et annule les invitations en attente de l’organisation, y compris celles des postes.
- **Fermer les autres sessions et annuler les invitations** déconnecte les autres sessions de toute l’organisation. **Retirer toutes mes clés d’accès** supprime les clés du compte courant et ferme ses autres sessions. La déconnexion et l’expiration de la session Web au bout de quatre heures interrompent les prises en main correspondantes.
- Le pilote ne propose pas encore de récupération autonome en cas de perte du mot de passe ou du second facteur. Une clé d’accès permet encore une connexion ordinaire mais ne permet pas de réinitialiser ces facteurs. Prévoir une sauvegarde avant de migrer le propriétaire.

## Exploitation et limites

Pour une installation existante, sauvegarder PostgreSQL et `.env.directory` avant la [mise à jour du service](controle.md). Le premier `./directory.sh start` ajoute automatiquement `DIRECTORY_AUTH_KEY` si elle manque. Sauvegarder à nouveau le fichier après ce démarrage. Protéger la sauvegarde séparément de la base. Cette clé chiffre les secrets TOTP et doit être restaurée avec la base. Sa perte ou son remplacement rend les codes inutilisables. Aucun compte n’est créé au démarrage.

La console reste privée. Garder les ports 28788 et 28789 sur la boucle locale. Le service HTTPS des postes sur 443 utilise leurs certificats clients. Pour un futur frontal HTTPS dédié à la console, configurer `DIRECTORY_ORIGIN` avec son origine exacte sans barre finale, conserver le Host et isoler la liaison vers le contrôleur. Un changement de nom d’hôte impose de réenregistrer les clés d’accès via le mot de passe et le code TOTP. Un frontal HTTP seul ne transporte pas TURN/TCP.

**Avant toute ouverture publique**, tester la restauration et la récupération des comptes, revoir les permissions et l’isolation, encadrer les inscriptions libres et la consommation de ressources, prévoir la journalisation et les alertes, puis faire valider le déploiement HTTPS et le relais. Les limites de tentatives du contrôleur sont locales au processus. Une seule prise en main est possible à la fois sur l’ensemble de cette instance. Les contrôles automatisés ne constituent pas un audit complet.
