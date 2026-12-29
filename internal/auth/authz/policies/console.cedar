@id("inactive")
forbid (
    principal is User,
    action,
    resource == Console::"flais"
) when { !principal.active };

@id("console-access")
permit (
    principal is User,
    action == Action::"ConsoleAccess",
    resource == Console::"flais"
) when { principal.active };

@id("platform-admin")
permit (
    principal is User,
    action == Action::"PlatformAdmin",
    resource == Console::"flais"
) when { principal.active && principal.isAdmin };
