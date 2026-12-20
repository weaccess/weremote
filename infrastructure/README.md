# Prochain jalon réseau

Le laboratoire local se lance avec [Docker Compose](../docs/compose.md) ou `make lab`. Cette page décrit le prochain essai sur des machines de test autorisées. Le [profil Headscale 0.30](../docs/headscale.md) permet déjà de vérifier la coordination et la configuration HTTPS de Serve sur un réseau Docker isolé. Par défaut, aucun service n’est publié sur Internet.

## Préparer le pilote Windows 10 ou 11 x64

[Procédure OVH, accès direct ou Traefik, et inscription Windows](../docs/pilote-ovh.md)

- Un navigateur vierge sur un réseau distinct, sans extension ni VPN.
- Une machine Linux stable accessible depuis les deux réseaux, avec DNS et certificats. Prévoir une signalisation HTTPS, un relais TURN avec interface privée et un repli TURN sur TLS/TCP 443.
- Un poste Windows 10 ou 11 x64 et une passerelle inscrits via le client libre Tailscale dans Headscale. Prévoir un DERP privé et vérifier l’absence de dépendance aux services hébergés de Tailscale.

Le chemin standard Windows attend Tailscale Serve et refuse les offres locales. Headscale 0.30 annonce désormais les domaines nécessaires à Serve avec DNS-01. Vérifier cette voie sur Windows, puis définir un canal authentifié entre l’agent et l’hôte qui respecte le consentement, les droits et la révocation. Le mode Direct ouvre normalement une écoute HTTP sur toutes les interfaces IPv4. Ne pas publier ces routes ni transmettre de jeton hôte au navigateur.

## Conditions pour poursuivre

| Essai | Résultat visé |
| --- | --- |
| Accès | Première image, clavier et souris en moins de 10 secondes dans 19 essais sur 20, hors consentement humain |
| Concurrence | Un seul contrôle du poste, y compris avec deux opérateurs et deux onglets |
| Isolement | Deux organisations avec des adresses privées identiques, aucun accès croisé, aucun autre port accessible via le relais |
| Révocation | Fermer la session et ses allocations en moins de 30 secondes si les droits sont retirés ou si leur renouvellement échoue |
| Transport | Tenir 30 minutes, répéter sans UDP côté navigateur puis via DERP privé. Vérifier le trajet et relever débit et latence |
| Charge | Distinguer 100 postes inscrits et 5, 10 puis 20 interventions simultanées |

Avant un déploiement cloud, remplacer la réservation en mémoire par une coordination atomique entre instances, avec identité vérifiée et journal d’audit. Pour l’édition sur site, vérifier l’autonomie et la restauration sans connexion au cloud WeRemote. Refaire les essais par système avant d’annoncer la compatibilité.
