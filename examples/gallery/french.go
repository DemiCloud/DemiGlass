package main

import "github.com/DemiCloud/DemiGlass/ui"

// frenchStrings translates the text the toolkit shows itself, to show how
// Config.Strings is used; run the gallery with -lang fr.
func frenchStrings() *ui.Strings {
	s := ui.EnglishStrings()
	s.Undo, s.Redo, s.Cut, s.Copy, s.Paste = "Annuler", "Rétablir", "Couper", "Copier", "Coller"
	s.Delete, s.SelectAll, s.CopyAll = "Supprimer", "Tout sélectionner", "Tout copier"
	s.OpenFile, s.SaveFile = "Ouvrir un fichier", "Enregistrer le fichier"
	s.OK, s.Cancel, s.Close, s.About = "OK", "Annuler", "Fermer", "À propos de"
	s.Date, s.Splitter, s.Previous, s.Next = "Date", "Séparateur", "Précédent", "Suivant"
	s.Calendar.Months = [12]string{"janvier", "février", "mars", "avril", "mai", "juin", "juillet", "août", "septembre", "octobre", "novembre", "décembre"}
	s.Calendar.MonthsAbb = [12]string{"janv.", "févr.", "mars", "avr.", "mai", "juin", "juil.", "août", "sept.", "oct.", "nov.", "déc."}
	s.Calendar.Weekdays = [7]string{"dimanche", "lundi", "mardi", "mercredi", "jeudi", "vendredi", "samedi"}
	s.Calendar.WeekAbb = [7]string{"di", "lu", "ma", "me", "je", "ve", "sa"}
	return &s
}
