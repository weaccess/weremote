package main

import (
	"fmt"
	"strings"
	"time"
	"unicode"
)

type mailField struct{ Label, Value string }

// Text is alternating normal and emphasized fragments. Data is always plain
// text, escaped by html/template, and shared by both MIME alternatives.
type mailContent struct {
	Lang, Subject, Title, Art, Tint, Accent, Footer string
	Text                                            []string
	Action, Link, Code, Expiry, Safety              string
	Rows                                            []mailField
}

func (c mailContent) tr(fr, en string) string {
	if c.Lang == "en" {
		return en
	}
	return fr
}

func newContent(english bool) mailContent {
	c := mailContent{Lang: "fr", Tint: "#efeeff", Accent: "#5348e4"}
	if english {
		c.Lang = "en"
	}
	c.Footer = c.tr("E-mail automatique de WeRemote", "Automated WeRemote email")
	return c
}

func (c mailContent) plain() string {
	blocks := []string{c.Title, strings.Join(c.Text, "")}
	for _, v := range []string{c.Link, c.Code, c.Expiry} {
		if v != "" {
			blocks = append(blocks, v)
		}
	}
	if len(c.Rows) > 0 {
		lines := make([]string, 0, len(c.Rows))
		for _, row := range c.Rows {
			lines = append(lines, row.Label+c.tr(" : ", ": ")+row.Value)
		}
		blocks = append(blocks, strings.Join(lines, "\r\n"))
	}
	if c.Safety != "" {
		blocks = append(blocks, c.Safety)
	}
	return strings.Join(blocks, "\r\n\r\n")
}

func (c mailContent) role(role string) string {
	if role == "technician" {
		return c.tr("Technicien", "Technician")
	}
	return c.tr("Administrateur", "Administrator")
}

func linkContent(l emailLink, url string, english bool) mailContent {
	c := newContent(english)
	t := c.tr
	c.Link = url
	c.Art = "mail"
	c.Expiry = t("Lien à usage unique, valable 30 minutes", "One-time link, valid for 30 minutes")
	c.Safety = t("Si vous n’êtes pas à l’origine de cette demande, ignorez cet e-mail. Ne partagez ce lien avec personne.", "If you didn’t request this, ignore this email. Never share this link.")
	if l.Purpose == "invite" || (l.Purpose == "create" && l.AdminID != "") {
		c.Safety = t("Si vous ne connaissez pas cette organisation, ignorez cet e-mail. Ne transférez pas votre lien d’invitation.", "If you don’t recognize this organization, ignore this email. Keep your invitation link private.")
	}
	switch l.Purpose {
	case "invite":
		c.Art = "invite"
		c.Expiry = t("Lien à usage unique, sans date d’expiration. L’organisation peut annuler cette invitation.", "One-time link with no expiration date. The organization can cancel this invitation.")
		c.Subject = fmt.Sprintf(t("Invitation à rejoindre %s sur WeRemote", "You’re invited to join %s on WeRemote"), l.Tenant)
		c.Title = t("Rejoignez votre équipe", "Join your team")
		role := strings.ToLower(c.role(l.Role))
		c.Text = []string{t("L’organisation ", "The "), l.Tenant, t(" vous invite à rejoindre son équipe en tant que ", " organization has invited you to join as a "), role, t(". Créez votre compte pour accéder aux appareils qui vous sont attribués.", ". Create your account to access your assigned devices.")}
		if l.Role == "admin" {
			c.Text[2] = t(" vous invite à rejoindre son équipe en tant qu’", " organization has invited you to join as an ")
			c.Text[4] = t(". Créez votre compte pour gérer le parc.", ". Create your account to manage the fleet.")
		}
		c.Action = t("Accepter l’invitation", "Accept invitation")
	case "reset":
		c.Art = "lock"
		c.Subject = t("Réinitialisation de votre mot de passe WeRemote", "Reset your WeRemote password")
		c.Title = t("Réinitialisez votre mot de passe", "Reset your password")
		c.Text = []string{t("Vous avez demandé à modifier votre mot de passe WeRemote. La double authentification restera active après ce changement.", "You requested a password reset for your WeRemote account. Two-factor authentication will stay on after the change.")}
		c.Action = t("Choisir un nouveau mot de passe", "Choose a new password")
		c.Expiry = t("Lien à usage unique, valable 15 minutes", "One-time link, valid for 15 minutes")
		c.Safety = t("Vous n’avez rien demandé ? Ignorez cet e-mail. Votre mot de passe restera inchangé. Ne partagez pas ce lien.", "If you didn’t request this, ignore this email. Your password will stay the same. Never share this link.")
	case "create":
		if l.AdminID != "" {
			c.Subject = t("Invitation à créer votre organisation sur WeRemote", "Invitation to create your WeRemote organization")
			c.Title = t("Créez votre organisation", "Create your organization")
			c.Text = []string{t("Vous avez reçu une invitation à créer l’organisation ", "You’ve been invited to create the "), l.Tenant, t(" sur WeRemote. Vous en serez propriétaire et pourrez gérer ses utilisateurs et ses appareils.", " organization on WeRemote. As its owner, you can manage users and devices.")}
			c.Action = t("Configurer mon organisation", "Set up my organization")
		} else {
			c.Subject = t("Confirmez votre adresse e-mail sur WeRemote", "Confirm your email address on WeRemote")
			c.Title = t("Confirmez votre adresse e-mail", "Confirm your email address")
			c.Text = []string{t("Vous avez demandé à créer l’organisation ", "You asked to create the "), l.Tenant, t(" sur WeRemote. Confirmez votre adresse e-mail pour poursuivre votre inscription.", " organization on WeRemote. Confirm your email address to continue signing up.")}
			c.Action = t("Confirmer mon adresse", "Confirm my email")
		}
	case "migrate", "bootstrap":
		c.Subject = t("Confirmez votre adresse pour votre compte WeRemote", "Confirm your email for your WeRemote account")
		c.Title = t("Associez votre adresse e-mail", "Link your email address")
		c.Text = []string{t("Confirmez cette adresse pour l’associer à votre compte WeRemote dans l’organisation ", "Confirm this email address to link it to your WeRemote account in the "), l.Tenant, t(".", " organization.")}
		c.Action = t("Associer mon adresse", "Link my email")
	}
	return c
}

func factorContent(code string, english bool) mailContent {
	c := newContent(english)
	c.Subject = c.tr("WeRemote · Code de connexion", "WeRemote · Sign-in code")
	c.Title = c.tr("Votre code de connexion", "Your sign-in code")
	c.Text = []string{c.tr("Saisissez ce code dans la fenêtre de connexion WeRemote pour confirmer votre identité.", "To finish signing in, enter this code in the WeRemote window where you requested it.")}
	c.Art = "shield"
	c.Code = code
	c.Expiry = c.tr("Code valable 5 minutes · Une seule tentative", "Valid for 5 minutes · One attempt only")
	c.Safety = c.tr("Ne communiquez ce code à personne, même à un technicien. Si vous n’avez pas tenté de vous connecter, changez votre mot de passe.", "Never share this code with anyone, including a technician. If you didn’t try to sign in, change your password.")
	return c
}

func closureContent(tenant, code string, english bool) mailContent {
	c := newContent(english)
	c.Subject = c.tr("Code de suppression définitive de votre organisation", "Code to permanently delete your organization")
	c.Title = c.tr("Confirmer la suppression", "Confirm permanent deletion")
	c.Text = []string{c.tr("Saisissez ce code uniquement pour supprimer l’organisation ", "This code permanently deletes the "), tenant, c.tr(", tous ses comptes et les inscriptions de ses appareils. ", " organization, all its accounts and device registrations. "), c.tr("Cette action est irréversible.", "This cannot be undone.")}
	c.Art, c.Tint, c.Accent = "danger", "#fff1f3", "#bd3045"
	c.Code = code
	c.Expiry = c.tr("Code valable 5 minutes", "Valid for 5 minutes")
	c.Safety = c.tr("Ne partagez pas ce code. Si vous n’avez pas demandé cette suppression, changez immédiatement votre mot de passe.", "Never share this code. If you didn’t request deletion, change your password immediately.")
	return c
}

func (c *mailContent) field(fr, en, value string) {
	// Keep untrusted aliases in their own line and strip directional controls.
	value = strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return ' '
		}
		return r
	}, value)
	c.Rows = append(c.Rows, mailField{c.tr(fr, en), value})
}

func memberContent(tenant, member, role string, activated time.Time, english bool) mailContent {
	c := newContent(english)
	c.Art = "member"
	c.Title = c.tr("Nouveau compte activé", "New account activated")
	c.Subject = "WeRemote · " + c.Title
	c.Text = []string{c.tr("Un membre vient d’activer son compte dans votre organisation.", "A member has activated their account in your organization.")}
	c.field("Organisation", "Organization", tenant)
	c.field("Compte", "Account", member)
	c.field("Rôle", "Role", c.role(role))
	c.field("Date", "Date", activated.UTC().Format("2006-01-02 15:04 UTC"))
	c.Safety = c.tr("Vous ne reconnaissez pas ce compte ? Désactivez-le dans Paramètres → Utilisateurs et vérifiez les sessions récentes.", "Don’t recognize this account? Disable it in Settings → Users and review recent sessions.")
	return c
}

// Operator messages deliberately accept neither credentials nor action links.
func opsContent(kind, tenant, label string, android bool, created time.Time, english bool) mailContent {
	c := newContent(english)
	t := c.tr
	c.Footer = t("Notifications d’exploitation", "Operations notifications")
	c.field("Organisation", "Organization", tenant)
	switch kind {
	case "requested", "activated":
		c.field("Adresse e-mail", "Email address", label)
		if kind == "requested" {
			c.Art = "mail"
			c.Title = t("Demande d’inscription", "Sign-up request")
			c.Text = []string{t("Une demande de création d’organisation a été reçue. Le propriétaire doit encore confirmer son adresse e-mail.", "Someone requested a new organization. The owner’s email address is awaiting confirmation.")}
		} else {
			c.Art = "member"
			c.Title = t("Inscription validée", "Sign-up completed")
			c.Text = []string{t("Le propriétaire a confirmé son adresse e-mail et terminé la création de son organisation.", "The owner confirmed their email address and finished creating the organization.")}
		}
	case "closed":
		c.Art, c.Tint = "danger", "#fff1f3"
		c.Title = t("Organisation clôturée", "Organization closed")
		c.Text = []string{t("La clôture est terminée. Les comptes et les inscriptions des appareils de cette organisation ont été supprimés définitivement.", "The organization has been closed. Its accounts and device registrations were permanently deleted.")}
	case "registered", "revoked", "deleted":
		platform := "Windows"
		if android {
			platform = "Android"
		}
		c.field("Appareil", "Device", label)
		c.field("Plateforme", "Platform", platform)
		switch kind {
		case "registered":
			c.Art = "device"
			c.Title = t("Nouvel appareil enregistré", "New device registered")
			c.Text = []string{t("Un nouvel appareil a rejoint le parc.", "A new device has joined the fleet.")}
		case "revoked":
			c.Art, c.Tint = "revoked", "#fff6e9"
			c.Title = t("Appareil révoqué", "Device revoked")
			c.Text = []string{t("Cet appareil ne peut plus se connecter à l’organisation. Sa fiche reste dans le parc.", "This device can no longer connect to the organization. Its record remains in the inventory.")}
		case "deleted":
			c.Art, c.Tint = "deleted", "#fff1f3"
			c.Title = t("Appareil supprimé", "Device removed")
			c.Text = []string{t("La fiche de cet appareil a été supprimée définitivement du parc.", "This device record was permanently deleted from the inventory.")}
		}
	}
	c.field("Date", "Date", created.UTC().Format("2006-01-02 15:04:05 UTC"))
	c.Subject = "WeRemote · " + c.Title
	return c
}
