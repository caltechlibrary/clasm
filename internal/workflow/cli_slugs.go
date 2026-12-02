package workflow

// DomainCLISlugs lists every domain's command-line name, in picker order.
func DomainCLISlugs() []string {
	var out []string
	for _, item := range domainItems {
		if item.cliSlug != "" {
			out = append(out, item.cliSlug)
		}
	}
	return out
}

// LeafCLISlugs lists the command-line names of the actions under one domain,
// in menu order; nil for an unknown domain. They are the same names
// LeafCLISlugExists accepts.
func LeafCLISlugs(domainSlug string) []string {
	var out []string
	add := func(slug string) {
		if slug != "" {
			out = append(out, slug)
		}
	}
	switch domainSlug {
	case ComputeDomainCLISlug:
		for _, i := range mainMenuItems {
			add(i.cliSlug)
		}
	case RDMBackupRestoreDomainCLISlug:
		for _, i := range rdmMenuItems {
			add(i.cliSlug)
		}
	case RDMMigrationDomainCLISlug:
		add(RunRecipeCLISlug)
	case KeyManagementDomainCLISlug:
		for _, i := range keyMgmtMenuItems {
			add(i.cliSlug)
		}
	case IAMDomainCLISlug:
		for _, i := range iamMenuItems {
			add(i.cliSlug)
		}
	case S3DomainCLISlug:
		for _, i := range s3MenuItems {
			add(i.cliSlug)
		}
	case TagManagementDomainCLISlug:
		for _, i := range tagMgmtMenuItems {
			add(i.cliSlug)
		}
	case ConfigurationDomainCLISlug:
		for _, i := range configureMenuItems {
			add(i.cliSlug)
		}
	}
	return out
}
