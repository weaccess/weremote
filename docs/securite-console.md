# Revue de sécurité de la console WeRemote

**Décision pour le pilote du 21 décembre 2026 — maintenir la console privée.** Un essai HTTPS avec une liste d’adresses autorisées est l’étape suivante. Une ouverture à tout Internet avec prise en main autonome nécessite encore des validations et des travaux sur le relais.

## Périmètre et preuves

Revue du contrôleur Go, des routes Web, de PostgreSQL, du flux d’inscription, des cookies, des rôles et de la configuration Compose du dépôt. Tests exécutés sur deux organisations de test avec Docker Compose, Chromium, un authentificateur WebAuthn virtuel et un serveur SMTP local isolé. Aucun envoi vers une boîte réelle. Les tests de vidéo utilisent le moteur natif avec un poste de test synthétique.

| Contrôle | Constat et résultat |
|---|---|
| Comptes | Une adresse normalisée et vérifiée identifie une organisation. Aucun rattachement par simple nom ou domaine e-mail. Mandat du propriétaire vérifié côté serveur. Les migrations préservent les certificats. |
| Invitations | Lien aléatoire de 32 octets dans le fragment de l’URL, retiré de l’historique à l’ouverture. Seule son empreinte est enregistrée. Expiration à 30 minutes. Consommation atomique lors de l’activation. Retrait vérifié même après l’étape QR. |
| Authentification | Mot de passe bcrypt coût 12, TOTP chiffré par AES-GCM ou code e-mail à six chiffres, défi de cinq minutes à usage unique. Rejeu du code TOTP refusé. Passkey avec vérification de l’utilisateur. Le serveur refuse le démarrage si la clé de chiffrement ne déchiffre pas l’échantillon TOTP contrôlé. |
| Sessions | Cookie hôte seul, Secure, HttpOnly et SameSite Strict. Quatre heures maximum. Les opérations sensibles exigent une authentification récente par mot de passe et code. Confiance de sept jours désactivée par défaut, révocable. |
| Autorisations | Tests d’isolation inter-organisations et de restriction d’un technicien à un site et un groupe. Les changements de droits déconnectent le membre. La session émettrice est vérifiée à l’ouverture et pendant le relais. La déconnexion interrompt la vidéo. |
| Interface | Origine et hôte configurés explicitement. Les écritures exigent Origin et un en-tête applicatif. CSP, protection contre l’intégration en iframe, interdiction du cache, HSTS sur l’origine HTTPS. Le script Turnstile est réservé à la page d’inscription configurée. |
| Messagerie | Connexion SMTP sous TLS 1.2 minimum avec vérification du nom du relais. STARTTLS avec authentification testé en local. Pas de repli en clair. Les liens sont construits depuis DIRECTORY_ORIGIN. Réponse publique générique et traitement asynchrone. |
| Anti-abus | Par adresse et type de lien, au plus trois envois par heure et au moins une minute entre envois, compteurs en base. Limites en mémoire par processus pour les connexions, les IP et la concurrence. La configuration refuse les inscriptions publiques libres sans clés Turnstile. |
| Conteneurs | Console et TURN/TCP sur la boucle locale, PostgreSQL sur réseau interne sans port publié. Contrôleur sans capacités Linux, utilisateur 10001, racine en lecture seule. La variable SMTP reste lisible par les opérateurs Docker. |
| Dépendances | Tests Go avec détecteur de courses, go vet et go mod verify réussis. govulncheck v1.11.0 ne signale aucune vulnérabilité connue dans les chemins analysés du contrôleur et le binaire Linux extrait du conteneur de test (Go 1.26.12). |
| Client distribué | SHA-256 du fichier égal au manifeste de la version 2.3.2. La table de signature du fichier PE est vide. Le manifeste et le fichier sont servis par la même origine. |

Cette revue ne vérifie ni le système du VPS, ni son pare-feu, ni Traefik, ni les certificats publics, ni le fournisseur SMTP, ni le service Turnstile réel. La vérification des modules Go ne couvre pas le code natif Windows, le noyau, les paquets du système et toutes les images. Il ne s’agit pas d’une certification indépendante.

## Points à traiter avant ouverture

| Priorité | Sujet | Condition de passage |
|---|---|---|
| Bloquant pour un accès distant sans tunnel | Le relais lance un seul écouteur et annonce 127.0.0.1:28789 au navigateur. Le port transporte TURN/TCP. Un routeur HTTP ne le transporte pas. | Prévoir un relais TURN sous TLS avec identité vérifiée, autorisations isolées, quotas de débit et de sessions, puis tester deux clients et plusieurs réseaux. Ne pas publier le port actuel sur Internet. |
| Bloquant pour la console publique | Frontal de production absent du périmètre. L’origine HTTPS configurée ne chiffre pas le trajet HTTP entre le frontal et le contrôleur. | Valider le certificat, les redirections, les filtrages et l’étanchéité du réseau. Si Traefik est sur un autre hôte, établir une liaison privée chiffrée et authentifiée. Ne jamais exposer directement 28788. |
| Élevée | La perte de tous les facteurs du propriétaire peut bloquer le parc. Le code par e-mail dépend du contrôle de la boîte. | Protéger les comptes privilégiés par application ou passkey, sécuriser la boîte et les sauvegardes. Définir une récupération vérifiée et tester une restauration complète des données et de la clé avant généralisation. |
| Élevée | Le processus voit l’adresse TCP du proxy. Une saturation ou un redémarrage affecte les compteurs en mémoire. Les utilisateurs partagent un relais et les ressources du même contrôleur. | Limiter par IP réelle au frontal, définir des quotas par organisation, contrôler la charge, superviser les échecs et les coûts SMTP. Vérifier Turnstile avant inscription libre. |
| Élevée pour la diffusion du client | Exécutable Windows non signé. | Signer et horodater le client avec Authenticode, vérifier la provenance des builds et publier une preuve d’intégrité indépendante avant diffusion large. |
| À renforcer | Journaux techniques partiels. L’historique des sessions conserve des données personnelles. | Protéger les journaux, fixer la rétention, ajouter les alertes et tracer les changements de rôles et les accès sensibles dans un stockage indépendant. Tester la séparation des accès avec un tiers. |

## Préparation d’un pilote HTTPS restreint

1. Sauvegarder la base, les certificats et `.env.directory`. Restaurer une copie isolée pour vérifier que les codes TOTP sont lisibles. Configurer le [SMTP et la migration privée](comptes.md). Contrôler que l’adresse du propriétaire est vérifiée et que sa connexion fonctionne avec mot de passe et code avant de changer d’origine.
2. Préparer un hôte dédié, par exemple `console.weaccess.pro`. Conserver `annuaire.weaccess.pro` et son TLS client pour les postes. Limiter l’accès au frontal aux adresses de test. Conserver le Host d’origine, écraser les en-têtes transférés fournis par les clients, refuser la mise en cache des API et éviter la journalisation des corps, cookies et liens. N’autoriser que le frontal à joindre le service d’administration.
3. Pour la phase sur invitation uniquement, préparer les paramètres suivants dans `.env.directory`. Le passage à cette origine désactive l’URL localhost de la console. L’URL du frontal doit donc déjà être opérationnelle.

```dotenv
DIRECTORY_ORIGIN=https://console.weaccess.pro
DIRECTORY_SIGNUP=invite
DIRECTORY_TRUST_BROWSER=false
```

4. Redémarrer le contrôleur pendant une fenêtre de maintenance. Valider en HTTPS la connexion, la création d’une nouvelle passkey pour ce domaine, une invitation, son retrait, la déconnexion et les restrictions de chaque rôle. Ne pas ouvrir les inscriptions libres à ce stade. Si l’essai échoue, remettre l’origine privée précédente, redémarrer et réémettre les invitations nécessaires.
5. Pour une phase ultérieure, enregistrer le nom d’hôte chez Cloudflare Turnstile, configurer `DIRECTORY_TURNSTILE_SITE_KEY` et `DIRECTORY_TURNSTILE_SECRET` puis définir `DIRECTORY_SIGNUP=open`. Le serveur valide l’action `signup` et le nom d’hôte. Vérifier le refus d’une preuve absente et le succès d’une preuve réelle. Sans Turnstile, conserver le mode sur invitation.

## Reproduire les contrôles dans un environnement isolé

```sh
make test
go mod verify
go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./cmd/directory
WEREMOTE_CONTROL_TEST=1 python3 tests/directory.py
WEREMOTE_CONTROL_TEST=password python3 tests/directory.py
```

Les tests Compose créent leur propre projet et leur propre volume. Ils requièrent Go, Docker Compose, OpenSSL, Python, Chromium, Playwright et les [prérequis du moteur natif](../README.md). Les données des boîtes locales temporaires sont supprimées à la fin du test. N’utiliser aucune adresse réelle dans ces tests.
