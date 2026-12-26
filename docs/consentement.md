# Étape 4C.1 — Inscription graphique et accord temporaire

Ce pilote permet à l’administrateur d’une organisation de demander un accord à une personne devant un poste inscrit. L’accord porte sur un **test de consentement**. Il ne lance aucune capture, ne donne aucun accès au clavier ou à la souris et n’émet aucun jeton de prise en main.

## Mettre à jour un pilote 4B

Sur le VPS, conserver `.env.directory` et les volumes. La migration PostgreSQL ajoute les champs de disponibilité et de demande au démarrage. La mise à jour redémarre le contrôleur. Elle conserve les organisations, leurs clés et les identités des postes.

```bash
cd /srv/weremote
git pull --ff-only
./directory.sh start
./directory.sh status
```

Pour une première installation, commencer par le [déploiement de l’annuaire](annuaire.md). Utiliser le tunnel SSH existant et actualiser la [console](http://localhost:28788/) avec Ctrl+F5. Si nécessaire, rouvrir le tunnel depuis le poste administrateur.

```powershell
ssh -N -o ExitOnForwardFailure=yes -p 32133 -L 28788:127.0.0.1:28788 codex@adresse-du-vps
```

Sur Windows, arrêter l’ancienne commande `weremote online` avec Ctrl+C et quitter chaque ancienne icône TailRemote et WeRemote. Ouvrir la [console](console.md), choisir **Déploiement** et télécharger l’exécutable Windows x64.

## Ouvrir la fenêtre WeRemote

Lancer le fichier téléchargé avec le même compte Windows. La fenêtre affiche directement WeRemote. La commande historique reste compatible.

```powershell
.\WeRemote.exe --weremote
```

- **Profil déjà inscrit** — Le serveur enregistré est affiché sous la carte WeRemote. Utiliser le même compte Windows qu’à l’inscription. Si la fenêtre affiche les champs d’inscription de façon inattendue, vérifier le profil Windows et la version du client avant toute autre action.
- **Nouveau profil** — Dans la console d’administration de la bonne organisation, cliquer sur **Ajouter un poste**, renseigner si nécessaire l’alias, le site et le groupe, puis choisir **Générer le code**. [Copier le code d’enrôlement WR2](port-partage.md#clients-communs-au-cloud-et-aux-installations-sur-site) dans le champ **Invitation**. L’adresse **Serveur HTTPS** se remplit en lecture seule. La comparer avec celle communiquée par l’administrateur avant de cliquer sur **Inscrire ce poste** et de confirmer. Le code est à usage unique et valable dix minutes.

Si nécessaire, activer l’interrupteur dans la carte **WeRemote** et attendre **Prêt**. Le client mémorise ce choix pour les prochaines ouvertures. L’organisation est renvoyée par le contrôleur après vérification du certificat. Vérifier son nom. La commande historique `weremote online` signale uniquement la présence. La confirmation locale nécessite la fenêtre graphique.

## Recevoir une demande fenêtres fermées

La fenêtre WeRemote suit le thème du système. Le client portable ne nécessite aucun service supplémentaire. La case **Lancer au démarrage** permet de le lancer à l’ouverture de la session Windows.

1. Après confirmation de la disponibilité, cliquer sur la croix du panneau. WeRemote reste accessible depuis la zone de notification, éventuellement sous la flèche des icônes masquées. Si Windows ne peut pas ajouter l’icône, la fenêtre reste réduite dans la barre des tâches.
2. Attendre une minute pour dépasser le délai habituel de présence. Vérifier dans l’annuaire que le poste est encore disponible. Demander un accord. WeRemote doit réapparaître au prochain échange, normalement sous cinq secondes. Le consentement local reste obligatoire.
3. Pour retrouver la fenêtre, cliquer sur l’icône WeRemote ou relancer le fichier.
4. La croix refuse une demande encore en attente. Un partage de bureau déjà autorisé continue. Pour l’arrêter, utiliser **Retirer** ou le menu de l’icône. **Arrêter et quitter WeRemote** coupe la disponibilité et ferme le programme.

Après une nouvelle ouverture de session Windows, lancer le programme. Si l’interrupteur était activé, attendre **Prêt**. Le client reprend aussi la disponibilité en mode avec accord local. Pour rester hors ligne à la prochaine ouverture, désactiver l’interrupteur avant de quitter.

## Tester la demande

1. Dans l’annuaire, vérifier l’organisation, le nom et l’identifiant du poste. Cliquer sur **Test d’accord** ou **Demander un accord** selon la version du client. Un code de six chiffres apparaît pendant 60 secondes au maximum. Le code est communiqué uniquement lors de la création de la demande. Si la page est rechargée, annuler puis recommencer.
2. Communiquer ces chiffres à la personne devant le poste via un canal de confiance. La personne vérifie l’identité de l’administrateur. Chaque administrateur possède un compte individuel. Pour ce test, le poste ne présente pas l’identité de l’opérateur.
3. Sur Windows, choisir **Refuser** ou saisir les six chiffres et cliquer sur **Autoriser**. Un code erroné clôture la demande. La validation est limitée à une tentative par demande.
4. Si l’accord est donné, vérifier **Accord temporaire donné** dans la console. L’accord expire au bout de 60 secondes. **Retirer** sur le poste, **Annuler** dans l’annuaire ou la fermeture normale de la fenêtre permettent d’y mettre fin plus tôt. **Révoquer** supprime durablement l’autorisation du certificat du poste. Utiliser cette dernière action uniquement pour désinscrire le poste.
5. Contrôler que l’autre organisation ne voit ni le poste ni ses demandes. La déconnexion de l’administrateur annule les demandes et accords de sa session.

La fenêtre interroge le contrôleur en HTTPS toutes les cinq secondes. Quand les échanges cessent, le délai de disponibilité expire après 20 secondes. Une reconnexion après ce délai ne réactive pas un accord précédent. Le statut général « en ligne » peut rester visible pendant 45 secondes après une interruption brutale. La commande **Quitter** signale immédiatement la fin de disponibilité au serveur si le réseau fonctionne. Cette version mémorise uniquement la dernière décision par poste.

## Vérification automatisée

Le test Windows exerce la fenêtre native avec un serveur TLS local temporaire sur une machine GitHub Actions éphémère. Le test `python3 tests/directory.py` exerce le contrôleur PostgreSQL et la console avec deux organisations et des clients HTTPS de test. Vérifier aussi la chaîne complète sur le Windows 10 pilote avant le passage à la vidéo.
