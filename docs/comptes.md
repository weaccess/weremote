# Comptes et accès à la console

Toutes les opérations concernant les comptes passent par le Web. Un e-mail vérifié identifie une personne dans une seule organisation. L’organisation est déterminée par le serveur. Le domaine de messagerie ne donne aucun droit. Par défaut, la console suit les préférences de langue du navigateur. Le globe sur la page de connexion ou dans la console permet de mémoriser le français ou l’anglais sur ce navigateur.

## Configuration SMTP

Sur le VPS, sauvegarder PostgreSQL et le fichier privé `.env.directory` **avant la mise à jour**. Sur une installation neuve, `./directory.sh init` inclut les champs de messagerie. Sur une installation existante, compléter ce même fichier une seule fois avec les champs du [modèle](../infrastructure/directory.env.example). Conserver toutes les valeurs existantes, en particulier `DIRECTORY_AUTH_KEY`. Ne pas relancer `init`. Éviter les définitions en double.

```dotenv
DIRECTORY_SMTP_ADDR=smtp.example.org:587
DIRECTORY_SMTP_TLS=starttls
DIRECTORY_SMTP_FROM=weremote@weaccess.fr
DIRECTORY_SMTP_USER=weremote@weaccess.fr
DIRECTORY_SMTP_PASSWORD='REMPLACER_PAR_LE_SECRET_DU_RELAIS'
DIRECTORY_TRUST_BROWSER=false
```

Remplacer le serveur fictif et les identifiants par les valeurs données par le fournisseur. Le compte SMTP peut être distinct de l’expéditeur. Prévoir une autorisation d’envoi pour cette adresse. Le DNS chez BIND ou OVH ne permet pas de déduire le relais SMTP. Vérifier les enregistrements SPF, DKIM et DMARC avec le fournisseur d’envoi.

- Utiliser `starttls` avec STARTTLS obligatoire, généralement sur 587, ou `implicit` avec TLS immédiat, généralement sur 465. Le certificat du relais doit être valide pour le nom configuré. TLS 1.2 minimum. Le contrôleur utilise SMTP AUTH PLAIN sous TLS si des identifiants sont fournis. Laisser les deux champs d’authentification vides uniquement pour un relais privé autorisé.
- Restreindre `.env.directory` au compte de déploiement avec `chmod 600 .env.directory`. Les guillemets simples protègent notamment les caractères dollar dans Compose. Ne pas partager le fichier, le résultat de `docker compose config` ou l’inspection du conteneur. Les opérateurs Docker peuvent lire ces paramètres. Conserver une sauvegarde chiffrée hors du VPS.
- Sans SMTP, la vérification des adresses et la connexion avec code par mail sont indisponibles. L’origine publique HTTPS exige la configuration du relais. Le démarrage ne teste pas sa délivrabilité.
- Après modification, exécuter `./directory.sh start`, puis `./directory.sh status`. Les migrations SQL se font au démarrage. Contrôler l’envoi à une boîte de test autorisée et la réception du code avant de migrer le parc. Les erreurs d’envoi sont visibles dans les journaux du contrôleur sans mot de passe ni contenu de message.

## E-mails de WeRemote

Chaque envoi regroupe une version texte brut et une version HTML dans un seul e-mail (`multipart/alternative`). Le client de messagerie choisit la version à afficher. Les liens personnels, les codes et leur durée de validité sont aussi lisibles en texte brut. Les illustrations PNG sont intégrées au message, sans chargement distant ni pixel de suivi. Aucun PDF n’est nécessaire.

- La langue des invitations, confirmations, réinitialisations et codes suit celle de la demande dans la console. L’invitation précise le rôle d’administrateur ou de technicien. Une invitation à créer une organisation est distincte d’une invitation à rejoindre une équipe.
- Le propriétaire reçoit les avis d’activation des membres dans la langue enregistrée sur son compte.
- Les avis d’exploitation et de supervision destinés à `OPS_ALERT_EMAIL` utilisent `OPS_ALERT_LANGUAGE` dans `.env.directory`. Voir le [guide d’exploitation](exploitation.md).
- Le domaine affiché et les destinations des boutons proviennent de `DIRECTORY_ORIGIN`. Les déploiements sur site utilisent leur propre domaine.

Les 17 modèles couvrent l’invitation d’équipe, la réinitialisation du mot de passe, le code de connexion, l’inscription, l’invitation à créer une organisation, le rattachement d’adresse, le code de clôture, le compte activé, la demande d’inscription, l’inscription validée, l’ajout, la révocation et la suppression d’un appareil, la clôture définitive, l’alerte, le retour à la normale et le test de supervision.

## Migration du pilote

Conserver le [tunnel privé](controle.md) et ouvrir les liens sur l’ordinateur qui dispose du tunnel. Les liens privés pointent vers `localhost`. Un autre appareil ne peut pas les utiliser sans accès au même service. Les codes d’invitation d’administrateur de l’ancienne version sont invalidés. Envoyer de nouvelles invitations avec la console.

1. **Compte individuel de l’ancienne version** — ouvrir [Migrer mon compte](http://localhost:28788/#migration). Saisir l’organisation, l’identifiant existant, le mot de passe, le code de l’application et l’e-mail à vérifier. Confirmer le lien reçu uniquement si la demande vient de vous. Les sessions du compte sont fermées. Se reconnecter avec l’e-mail, le mot de passe existant et un nouveau code. Les droits, les postes et les clés d’accès du même domaine sont conservés.
2. **Organisation du pilote avec uniquement une clé partagée** — depuis le tunnel privé, ouvrir [Reprendre mon organisation](http://localhost:28788/#reprise-pilote). Fournir la clé et son e-mail. Le premier compte activé devient propriétaire et invalide la clé, les codes d’inscription de postes en attente et les demandes en cours. Les postes restent inscrits. Cette procédure est refusée en HTTPS et dès qu’un compte existe.
3. Vérifier les postes et les droits de chacun. Tester la connexion sur un second navigateur avant de fermer le premier. Un changement de nom d’hôte impose de réenregistrer les passkeys via mot de passe et code.

## Nouvelle organisation ou invitation

En HTTPS sur invitation, le propriétaire désigné par `DIRECTORY_SIGNUP_INVITER` peut envoyer un lien depuis **Administration → Paramètres → Utilisateurs → Inviter une nouvelle organisation**. Il doit avoir confirmé son second facteur depuis moins de cinq minutes. Le destinataire devient propriétaire de son propre parc, avec [une place gratuite](licences.md). L’émetteur ne reçoit aucun accès à ce parc. Sans émetteur désigné, la création de nouvelles organisations reste fermée dans ce mode. Voir le [guide d’exploitation](exploitation.md).

En inscription libre, **Créer un compte** demande l’identifiant de la nouvelle organisation (1 à 63 lettres ASCII, chiffres ou tirets, premier caractère alphanumérique) et l’e-mail. La réponse reste identique si le nom ou l’adresse est déjà utilisé. Une organisation existante se rejoint uniquement via une invitation nominative du propriétaire. En l’absence de courriel, vérifier les indésirables. Attendre au moins une minute avant un nouvel essai. Les exploitants peuvent [vérifier le lien et le quota depuis le VPS](exploitation.md#avis-dinscription-et-diagnostic-des-e-mails) avec `./directory.sh signup-status`.

Le lien de création d’une organisation est valable une seule fois pendant 30 minutes. Le lien ouvert, vérifier l’organisation, renseigner son nom et son mot de passe (14 caractères minimum, 72 octets maximum), puis choisir le second facteur. La page d’activation expire en cinq minutes. En cas d’erreur, rouvrir le lien tant qu’il reste valable. L’organisation et son propriétaire sont créés ensemble à la validation.

- **Application recommandée** — scanner le QR et saisir le code de l’application TOTP. Conserver une sauvegarde protégée du secret hors de la messagerie et séparée du mot de passe.
- **E-mail** — le lien initial vérifie l’adresse. Pour les connexions suivantes, le contrôleur envoie un code à six chiffres après validation du mot de passe. Il est valable cinq minutes pour une tentative. Un nouveau défi remplace le précédent. Éviter cette option pour les comptes à privilèges.
- **Clé d’accès** — dans **Mon compte**, enregistrer une passkey avec vérification locale de l’utilisateur. Elle peut ensuite servir directement à la connexion. La gestion des clés et de l’équipe exige une connexion par mot de passe et code datant de moins de cinq minutes.
- **Navigateur de confiance** — option désactivée par défaut. Avec `DIRECTORY_TRUST_BROWSER=true`, le membre peut autoriser ce navigateur pendant sept jours après vérification de son code. Le mot de passe reste exigé. Pour administrer la sécurité, cocher **Demander un code même sur ce navigateur**. La déconnexion ne supprime pas cette confiance. Utiliser **Mon compte → Oublier tous mes navigateurs de confiance**.

## Recevoir un code quand l’application est inaccessible

Le secours par e-mail est facultatif et désactivé par défaut. Il nécessite un relais SMTP configuré. L’application d’authentification reste le second facteur habituel.

1. Avant d’en avoir besoin, se connecter avec son mot de passe et le code de l’application. Dans les cinq minutes, ouvrir **Mon compte → Connexion de secours par e-mail → Activer le secours par e-mail**.
2. Lors d’une connexion ultérieure, saisir le mot de passe puis sélectionner **Recevoir un code par e-mail** sur l’écran de double authentification. Le contrôleur utilise uniquement l’adresse vérifiée du compte.
3. Saisir les six chiffres reçus. Le code expire après cinq minutes et une seule tentative est possible. En cas d’erreur, recommencer la connexion. Le serveur limite les envois à trois par minute et par compte.

Le code par e-mail remplace le défi de l’application pour cette tentative uniquement. Cette session permet d’utiliser le parc selon ses droits. Elle ne permet ni de mémoriser le navigateur ni d’effectuer les opérations exigeant une authentification récente, comme l’ajout d’une clé d’accès ou la modification des règles réseau.

Pour désactiver ce secours, revenir dans **Mon compte** dans les cinq minutes suivant une connexion par mot de passe et application. La désactivation ferme les sessions ouvertes avec ce mode et invalide les codes en cours. Une réinitialisation du mot de passe désactive aussi cette option.

**Sécurité.** Une personne disposant à la fois du mot de passe et de la messagerie peut se connecter si le secours est activé. Protéger la boîte par un second facteur indépendant. Privilégier les passkeys et les codes de secours hors ligne pour les comptes à privilèges. Si le secours par e-mail n’a pas été activé à l’avance, utiliser une clé d’accès ou l’un des codes déjà enregistrés.

## Récupérer son accès

### Mot de passe oublié

Depuis **Mot de passe oublié ?**, saisir l’adresse du compte. Pour protéger la confidentialité des utilisateurs, la réponse est identique pour une adresse connue ou inconnue. Le dernier lien émis est valable 15 minutes et ne fonctionne qu’une fois. L’ouvrir depuis un réseau autorisé pendant le pilote. Choisir un mot de passe de 14 caractères minimum et de 72 octets maximum.

La validation ferme les sessions du compte, interrompt les interventions associées et retire tous les navigateurs de confiance. Les demandes de second facteur lancées avec l’ancien mot de passe deviennent inutilisables. Les passkeys, le second facteur et les codes de secours restent enregistrés. La nouvelle connexion par mot de passe exige toujours un second facteur.

### Perte du second facteur

1. **Avant de perdre l’accès**, se connecter avec son mot de passe et son code. Ouvrir **Mon compte → Générer 10 codes de secours** dans les cinq minutes qui suivent.
2. Enregistrer les codes dans un coffre sécurisé ou les imprimer. Ils ne seront plus affichés après fermeture. Une nouvelle série invalide immédiatement la précédente.
3. Pour se connecter, cocher **Utiliser un code de secours** avant de saisir le mot de passe. Saisir un code inutilisé à la place du code habituel. Le navigateur ne sera pas mémorisé par cette connexion.

Un code ne remplace jamais le mot de passe. Il permet de générer une nouvelle série. Le remplacement de la clé TOTP et la récupération après perte de tous les facteurs restent à prévoir. Pour les comptes sensibles, privilégier TOTP et protéger séparément la boîte mail. Si le facteur choisi est l’e-mail, cette même boîte reçoit le lien de récupération et les codes de connexion.

### Journal de sécurité

Ouvrir **Mon compte → Journal de sécurité**. Chaque membre voit son activité. Le propriétaire voit aussi celle des membres de son organisation. Les 50 événements les plus récents des 30 derniers jours indiquent date, compte, action et IP du pair TCP. Les événements couvrent notamment les connexions, les erreurs de mot de passe et de second facteur, les réinitialisations, les clés d’accès, les codes de secours et la gestion des membres. Les refus sans compte identifié et les limitations restent dans les journaux techniques du contrôleur.

La base purge les événements de plus de 30 jours chaque heure. Définir aussi la rotation des journaux Docker. Ces journaux contiennent des données personnelles et ne constituent pas une piste d’audit indépendante. Le contrôleur ne journalise pas les mots de passe, les codes ni les liens.

## Utilisateurs et droits

Avec une licence valide, le propriétaire ouvre **Administration → Paramètres → Utilisateurs → Inviter un utilisateur** et saisit l’e-mail et le rôle. Il peut annuler une invitation en attente, changer les droits ou désactiver définitivement un membre. Un changement de droits déconnecte le membre et retire ses navigateurs de confiance. La désactivation conserve son adresse réservée et annule les invitations en attente de l’organisation, y compris les codes d’inscription de postes. **Mon compte → Fermer les autres sessions et annuler les invitations** retire aussi la confiance accordée aux navigateurs de l’organisation.

Le lien pour rejoindre une équipe est **à usage unique et sans date d’expiration**. Un nouvel envoi à la même adresse dans cette organisation remplace le lien précédent. Pour le retirer, sélectionner le membre en attente puis **Annuler l’invitation**. Si la page d’activation se ferme après cinq minutes, le destinataire peut rouvrir le lien reçu par e-mail. La mise à jour prolonge les invitations encore valides et laisse les liens déjà expirés inactifs.

Dès qu’un membre invité termine son inscription, le propriétaire de son organisation reçoit un courriel avec l’adresse du membre, le rôle attribué et la date d’activation en UTC. Une invitation en attente ou annulée ne déclenche aucun avis. Le message suit la langue du propriétaire à la création de son compte (français par défaut pour les comptes existants).

La base enregistre l’avis dans la même transaction que le compte. Si le relais SMTP échoue, l’activation reste valable et le contrôleur effectue jusqu’à six tentatives au total dans les 24 heures. Les échecs apparaissent sous `member_notice_failed` dans les journaux. Une réponse SMTP perdue peut entraîner un doublon.

| Rôle | Parc et interventions | Administration |
|---|---|---|
| Propriétaire | Toute l’organisation | Comptes, droits, parc et accès réseau |
| Administrateur | Toute l’organisation | Postes, révocations, sites, groupes et accès réseau |
| Technicien | Un site, éventuellement réduit à un groupe exact | Consultation et prise en main uniquement |

Dans cette version, utiliser le site comme premier niveau, par exemple le nom du client, et le groupe comme second niveau. Un groupe vide autorise tous les groupes du site. La correspondance respecte les majuscules. Déplacer ou renommer un site ou groupe modifie le périmètre des techniciens, y compris l’historique des postes affectés. Vérifier les droits après chaque changement de classement.

Les mêmes droits s’appliquent au [déverrouillage Windows](windows-service.md). Un technicien ne peut pas accéder à un poste sans site. Si un changement de site ou de groupe lui retire l’accès au PC, le contrôleur annule sa demande ou interrompt sa prise en main. Remettre le PC dans son périmètre ne relance pas l’intervention.

La session Web dure au maximum quatre heures. La déconnexion, l’expiration et la révocation interrompent les prises en main correspondantes. Les autorisations sur le poste restent nécessaires.

## Clôture définitive d’une organisation

Le **propriétaire** ouvre **Mon compte → Clôturer mon compte et mon organisation**. Cette commande reste disponible sans licence. Un administrateur délégué ou un technicien ne peut pas supprimer l’organisation. Pour retirer un seul collaborateur, utiliser **Paramètres → Utilisateurs**.

1. Lire l’avertissement et vérifier l’identifiant affiché. Saisir le mot de passe du propriétaire.
2. Recopier l’identifiant d’organisation. Saisir un nouveau code de l’application d’authentification ou le code de suppression reçu par e-mail selon le facteur configuré. Un code déjà utilisé pour la connexion ne peut pas être réutilisé.
3. Choisir **Supprimer définitivement l’organisation**. Le contrôle est valable cinq minutes pour un seul essai, dans la session qui l’a demandé. Une connexion par clé d’accès ou depuis un navigateur de confiance ne dispense pas de cette vérification.

**L’opération est irréversible.** Le contrôleur interrompt les interventions et révoque toutes les sessions. Il supprime le propriétaire, les autres comptes même désactivés, les clés d’accès, les codes de secours, les invitations, les appareils Windows et Android même hors ligne ou révoqués, les historiques, les règles réseau et la licence enregistrée. Une erreur de base de données annule l’ensemble de la suppression. Les agents restent installés sur les appareils. Une nouvelle inscription est nécessaire pour les réutiliser.

Une nouvelle organisation portant le même identifiant démarre sans les anciens appareils ni les anciens droits. Les limites temporaires contre les abus restent applicables. Pour empêcher la reprise d’une ancienne licence, le contrôleur conserve une empreinte et la révision maximale déjà importée. Toute nouvelle licence pour cet identifiant doit avoir une révision supérieure. Si le propriétaire était désigné pour inviter de nouvelles organisations, l’empreinte de cette désignation empêche sa réattribution automatique. L’exploitant doit choisir un autre propriétaire pour `DIRECTORY_SIGNUP_INVITER`.

Si les [notifications d’exploitation](exploitation.md#avis-dinscription-et-diagnostic-des-e-mails) sont activées, un seul courriel indique l’identifiant de l’organisation et l’heure de la clôture. Les avis de révocation ou de suppression individuelle déjà en attente restent livrables pendant 24 h à compter de l’opération concernée.

La clôture concerne la base active. Les copies locales, les e-mails déjà envoyés, les journaux techniques et les sauvegardes antérieures suivent leurs propres règles de conservation. Une restauration depuis une sauvegarde antérieure à la clôture nécessite de réappliquer les suppressions avant remise en service.

## Inscription publique

Le paramètre `DIRECTORY_SIGNUP` accepte `invite` ou `open`. Par défaut, la création d’organisations est ouverte sur localhost et réservée aux invitations en HTTPS. Créer le propriétaire avant de passer sur invitation uniquement. En HTTPS, `open` exige les deux clés Turnstile décrites dans le [guide de sécurité](securite-console.md). Le mode public interdit la confiance du navigateur. Quand les deux clés sont renseignées, une page de vérification Turnstile peut apparaître après trois échecs de connexion, même sur invitation.

## Accès réseau par organisation

Le filtre est désactivé par défaut. Un **propriétaire ou administrateur** peut le modifier pour toute son organisation. Les techniciens ne peuvent ni consulter ni changer les règles. Les contrôles d’identité et les rôles restent obligatoires.

1. Vérifier les adresses de sortie fixes du bureau et du VPN de secours. Les deux doivent déjà être admises par `DIRECTORY_ALLOWED_CIDRS` dans le [pilote HTTPS](port-partage.md). Sauvegarder la base et prévenir les utilisateurs de la déconnexion.
2. Se reconnecter avec mot de passe et double authentification. Dans les cinq minutes, ouvrir **Administration → Paramètres → Accès réseau**. Avec une passkey seule ou un navigateur de confiance, les règles sont consultables en lecture seule. Au besoin, choisir de demander un code à la connexion.
3. Vérifier **Votre adresse IP actuelle**. Le serveur lit l’adresse TCP directe. Si l’adresse est celle d’un proxy, d’un tunnel ou d’une passerelle partagée, toutes les personnes derrière cette adresse seront traitées de la même façon. Vérifier l’architecture avant activation. Les en-têtes `X-Forwarded-For` et `X-Real-IP` sont ignorés.
4. Activer **Filtrage par adresse IP** puis cliquer sur **Ajouter mon IP**. Ajouter les autres adresses ou plages, une par ligne, dans la limite de 64 entrées. Une correspondance suffit. Les adresses suivantes servent uniquement d’exemples.

| Type | Exemple | Effet |
| --- | --- | --- |
| Adresse unique | `203.0.113.42` | Cette adresse uniquement |
| Réseau IPv4 | `198.51.100.0/24` | Toute la plage du préfixe |
| Intervalle | `192.0.2.10-192.0.2.25` | Les deux bornes sont incluses |
| Réseau IPv6 | `2001:db8:20::/48` | Tout le préfixe IPv6 |
| Intervalle IPv6 | `2001:db8::10-2001:db8::1f` | Les deux bornes sont incluses |

5. Choisir **Enregistrer les règles**, puis confirmer. Une liste active doit inclure l’adresse utilisée pour l’enregistrement. Les entrées invalides, les préfixes avec des bits d’hôte, les préfixes `/0`, une liste active vide et les modifications concurrentes sont refusés. Les doublons sont retirés.
6. Se reconnecter et tester les deux réseaux autorisés, puis un réseau exclu. Consulter **Mon compte → Journal de sécurité**. Le propriétaire voit les événements de l’organisation. Les autres personnes voient ceux de leur compte.

**Effet immédiat** — chaque changement effectif ferme toutes les sessions connectées de l’organisation, y compris celle de l’administrateur, interrompt les interventions liées à ces sessions et oublie les navigateurs de confiance. Les règles persistent après redémarrage. Le contrôleur vérifie aussi l’adresse à chaque requête authentifiée. La page de connexion peut rester visible avant identification de l’organisation. Le filtre ne permet jamais d’élargir les réseaux autorisés au niveau du serveur.

**Périmètre** — il n’y a aucun changement pour les autres organisations, ni pour les connexions des agents. Les utilisateurs qui activent une invitation ou réinitialisent un mot de passe doivent aussi utiliser un réseau autorisé. Une demande de lien peut toujours recevoir une réponse générique.

**Retrait** — depuis un accès autorisé, décocher la case et enregistrer. L’adresse IP publique d’une box ou d’un mobile peut changer. Prévoir et vérifier un second accès fixe avant d’activer le filtre. Si tous les accès sont perdus, une intervention de l’exploitant après vérification d’identité sera nécessaire. Un code de secours ne lève pas la restriction réseau.

## Adresses temporaires

Le contrôleur refuse les domaines de messagerie jetable connus et leurs sous-domaines pour les inscriptions, invitations, reprises du pilote et migrations. Il revérifie les liens d’activation émis avant une mise à jour. La console signale le refus avant l’envoi du courriel.

La [liste embarquée](../cmd/directory/disposable/README.md) fonctionne hors ligne. Elle peut comporter des faux positifs et ne couvre pas tous les fournisseurs. Les comptes existants peuvent toujours se connecter et récupérer leur mot de passe. Le propriétaire peut revoir les membres existants dans **Administration → Paramètres → Utilisateurs** et révoquer les accès injustifiés.
