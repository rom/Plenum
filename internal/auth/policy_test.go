package auth

import "testing"

func TestPolicy_LogicDefaultsAndGrants(t *testing.T) {
	var none *Policy
	if !none.Can(RoleAdmin, PermTemplatePublish) || none.Can(RolePresenter, PermTemplatePublish) {
		t.Fatal("defaults: admins publish, presenters do not")
	}
	if !Can(RoleAdmin, PermTemplateManage) || Can(RolePresenter, PermTemplateManage) {
		t.Fatal("template.manage")
	}
	p := NewPolicy(map[string][]string{
		RolePresenter: {string(PermTemplatePublish), string(PermUsersManage)}, // the second is not grantable
		"ghost":       {string(PermTemplatePublish)},
	})
	if !p.Can(RolePresenter, PermTemplatePublish) {
		t.Fatal("grant ignored")
	}
	if p.Can(RolePresenter, PermUsersManage) || p.Can(RolePresenter, PermTemplateManage) {
		t.Fatal("non-grantable permission granted")
	}
	if p.Can(RoleAnalyst, PermTemplatePublish) || p.Can("ghost", PermTemplatePublish) {
		t.Fatal("grant leaked to other roles")
	}
	perms := p.Permissions(RolePresenter)
	if perms[len(perms)-1] != PermTemplatePublish || len(perms) != len(Permissions(RolePresenter))+1 {
		t.Fatalf("%v", perms)
	}
	if len(p.Permissions(RoleAdmin)) != len(Permissions(RoleAdmin)) {
		t.Fatal("admin permissions duplicated")
	}
	if !IsGrantable(PermTemplatePublish) || IsGrantable(PermAuditRead) {
		t.Fatal("grantable list")
	}
}
