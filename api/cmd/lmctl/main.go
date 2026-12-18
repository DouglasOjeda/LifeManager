// Command lmctl is the Life Manager admin CLI. It replaces signup, invites
// and password reset emails: users and households are only ever created
// here. It connects like the server: DATABASE_URL locally, or DB_SECRET_ARN,
// DB_HOST and DB_NAME in prod.
//
//	lmctl create-user    --email E --name N (--household NAME | --household-id ID) [--role owner]
//	lmctl add-member     --email E --household-id ID --role ROLE
//	lmctl set-role       --email E --household-id ID --role ROLE
//	lmctl reset-password --email E
//	lmctl disable-user   --email E
//	lmctl list-users
//
// Passwords are read from the terminal without echo, twice. When stdin is
// not a terminal, one line is read from stdin instead (for scripts).
// Passwords are never printed or logged.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"text/tabwriter"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/term"

	"github.com/DouglasOjeda/LifeManager/api/internal/core/auth"
	"github.com/DouglasOjeda/LifeManager/api/internal/core/household"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/config"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/db"
)

const usage = `usage: lmctl <command> [flags]

commands:
  create-user     --email E --name N (--household NAME | --household-id ID) [--role owner]
  add-member      --email E --household-id ID --role ROLE
  set-role        --email E --household-id ID --role ROLE
  reset-password  --email E
  disable-user    --email E
  list-users

Roles are owner, editor and viewer. Set DATABASE_URL, or in prod
DB_SECRET_ARN, DB_HOST and DB_NAME (as the server does).
Run "lmctl <command> -h" for a command's flags.
`

// errUsage means the command line was wrong; the message is already out.
var errUsage = errors.New("usage")

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	switch os.Args[1] {
	case "help", "-h", "--help":
		fmt.Print(usage)
		return
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	err := run(ctx, os.Args[1], os.Args[2:])
	stop()
	switch {
	case err == nil:
	case errors.Is(err, errUsage), errors.Is(err, flag.ErrHelp):
		os.Exit(2)
	default:
		fmt.Fprintln(os.Stderr, "lmctl:", err)
		os.Exit(1)
	}
}

// A command registers its flags on fs and returns the action to run once
// they are parsed.
type command func(fs *flag.FlagSet) func(ctx context.Context, pool *pgxpool.Pool) error

var commands = map[string]command{
	"create-user":    createUser,
	"add-member":     addMember,
	"set-role":       setRole,
	"reset-password": resetPassword,
	"disable-user":   disableUser,
	"list-users":     listUsers,
}

func run(ctx context.Context, name string, args []string) error {
	cmd, ok := commands[name]
	if !ok {
		fmt.Fprintf(os.Stderr, "lmctl: unknown command %q\n\n%s", name, usage)
		return errUsage
	}

	fs := flag.NewFlagSet("lmctl "+name, flag.ContinueOnError)
	action := cmd(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(os.Stderr, "lmctl %s: unexpected arguments: %s\n", name, strings.Join(fs.Args(), " "))
		fs.Usage()
		return errUsage
	}

	dbCfg, err := config.LoadDB(os.Getenv)
	if err != nil {
		return err
	}
	pool, err := db.Connect(ctx, dbCfg)
	if err != nil {
		return fmt.Errorf("connecting to database: %w", err)
	}
	defer pool.Close()

	return action(ctx, pool)
}

func createUser(fs *flag.FlagSet) func(context.Context, *pgxpool.Pool) error {
	email := fs.String("email", "", "login email (required)")
	name := fs.String("name", "", "display name (required)")
	householdName := fs.String("household", "", "name of a NEW household to create")
	householdID := fs.String("household-id", "", "id of an EXISTING household to join")
	role := fs.String("role", string(auth.Owner), "owner, editor or viewer")

	return func(ctx context.Context, pool *pgxpool.Pool) error {
		if err := required(fs, "email", *email, "name", *name); err != nil {
			return err
		}
		if (*householdName == "") == (*householdID == "") {
			return usageErr(fs, "give exactly one of --household (new) or --household-id (existing)")
		}
		var hid uuid.UUID
		if *householdID != "" {
			var err error
			if hid, err = parseID(*householdID); err != nil {
				return err
			}
		}
		parsedRole, err := household.ParseRole(*role)
		if err != nil {
			return err
		}

		password, err := readNewPassword()
		if err != nil {
			return err
		}
		u, err := household.NewService(pool).CreateUser(ctx, household.CreateUserParams{
			Email:         *email,
			DisplayName:   *name,
			Password:      password,
			HouseholdName: *householdName,
			HouseholdID:   hid,
			Role:          parsedRole,
		})
		if err != nil {
			return err
		}
		verb := "joined"
		if u.CreatedHousehold {
			verb = "created"
		}
		fmt.Printf("created user %s (%s)\n%s household %q (%s) as %s\n",
			u.Email, u.UserID, verb, u.HouseholdName, u.HouseholdID, u.Role)
		return nil
	}
}

func addMember(fs *flag.FlagSet) func(context.Context, *pgxpool.Pool) error {
	email := fs.String("email", "", "email of an existing user (required)")
	householdID := fs.String("household-id", "", "household id (required)")
	role := fs.String("role", "", "owner, editor or viewer (required)")

	return func(ctx context.Context, pool *pgxpool.Pool) error {
		if err := required(fs, "email", *email, "household-id", *householdID, "role", *role); err != nil {
			return err
		}
		hid, err := parseID(*householdID)
		if err != nil {
			return err
		}
		r, err := household.ParseRole(*role)
		if err != nil {
			return err
		}
		if err := household.NewService(pool).AddMember(ctx, *email, hid, r); err != nil {
			return err
		}
		fmt.Printf("added %s to household %s as %s\n", *email, hid, r)
		return nil
	}
}

func setRole(fs *flag.FlagSet) func(context.Context, *pgxpool.Pool) error {
	email := fs.String("email", "", "member's email (required)")
	householdID := fs.String("household-id", "", "household id (required)")
	role := fs.String("role", "", "owner, editor or viewer (required)")

	return func(ctx context.Context, pool *pgxpool.Pool) error {
		if err := required(fs, "email", *email, "household-id", *householdID, "role", *role); err != nil {
			return err
		}
		hid, err := parseID(*householdID)
		if err != nil {
			return err
		}
		r, err := household.ParseRole(*role)
		if err != nil {
			return err
		}
		if err := household.NewService(pool).SetRole(ctx, *email, hid, r); err != nil {
			return err
		}
		fmt.Printf("%s is now %s in household %s\n", *email, r, hid)
		return nil
	}
}

func resetPassword(fs *flag.FlagSet) func(context.Context, *pgxpool.Pool) error {
	email := fs.String("email", "", "user's email (required)")

	return func(ctx context.Context, pool *pgxpool.Pool) error {
		if err := required(fs, "email", *email); err != nil {
			return err
		}
		password, err := readNewPassword()
		if err != nil {
			return err
		}
		if err := auth.NewAdmin(pool).ResetPassword(ctx, *email, password); err != nil {
			return err
		}
		fmt.Printf("password reset for %s; all their sessions are logged out\n", *email)
		return nil
	}
}

func disableUser(fs *flag.FlagSet) func(context.Context, *pgxpool.Pool) error {
	email := fs.String("email", "", "user's email (required)")

	return func(ctx context.Context, pool *pgxpool.Pool) error {
		if err := required(fs, "email", *email); err != nil {
			return err
		}
		if err := auth.NewAdmin(pool).DisableUser(ctx, *email); err != nil {
			return err
		}
		fmt.Printf("disabled %s; all their sessions are logged out\n", *email)
		return nil
	}
}

func listUsers(_ *flag.FlagSet) func(context.Context, *pgxpool.Pool) error {
	return func(ctx context.Context, pool *pgxpool.Pool) error {
		rows, err := household.NewService(pool).ListUsers(ctx)
		if err != nil {
			return err
		}
		return printUsers(os.Stdout, rows)
	}
}

func printUsers(w io.Writer, rows []household.UserRow) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "EMAIL\tNAME\tHOUSEHOLD\tHOUSEHOLD ID\tROLE\tDISABLED")
	for _, r := range rows {
		householdName, householdID, role := "-", "-", "-"
		if r.HouseholdID != uuid.Nil {
			householdName, householdID, role = r.HouseholdName, r.HouseholdID.String(), string(r.Role)
		}
		disabled := "no"
		if r.DisabledAt != nil {
			disabled = r.DisabledAt.UTC().Format("2006-01-02 15:04 UTC")
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", r.Email, r.DisplayName, householdName, householdID, role, disabled)
	}
	return tw.Flush()
}

// required checks that each flag (given as name, value pairs) was set.
func required(fs *flag.FlagSet, pairs ...string) error {
	var missing []string
	for i := 0; i+1 < len(pairs); i += 2 {
		if strings.TrimSpace(pairs[i+1]) == "" {
			missing = append(missing, "--"+pairs[i])
		}
	}
	if len(missing) > 0 {
		return usageErr(fs, "missing required flags: "+strings.Join(missing, ", "))
	}
	return nil
}

func usageErr(fs *flag.FlagSet, msg string) error {
	fmt.Fprintf(os.Stderr, "%s: %s\n", fs.Name(), msg)
	fs.Usage()
	return errUsage
}

func parseID(s string) (uuid.UUID, error) {
	id, err := uuid.Parse(strings.TrimSpace(s))
	if err != nil {
		return uuid.Nil, fmt.Errorf("--household-id %q is not a valid id", s)
	}
	return id, nil
}

// readNewPassword asks for a password twice without echo when stdin is a
// terminal, and reads one line from stdin otherwise. It checks the policy
// before asking for the confirmation so a too short password fails fast.
func readNewPassword() (string, error) {
	fd := int(os.Stdin.Fd()) //nolint:gosec // a file descriptor always fits in an int
	if !term.IsTerminal(fd) {
		pw, err := readLine(os.Stdin)
		if err != nil {
			return "", err
		}
		return pw, auth.ValidatePasswordPolicy(pw)
	}

	pw, err := promptHidden(fd, "New password: ")
	if err != nil {
		return "", err
	}
	if err := auth.ValidatePasswordPolicy(pw); err != nil {
		return "", err
	}
	again, err := promptHidden(fd, "Repeat password: ")
	if err != nil {
		return "", err
	}
	if pw != again {
		return "", errors.New("passwords do not match")
	}
	return pw, nil
}

// promptHidden reads one line with echo off. main's signal context catches
// Ctrl-C to cancel database work, which would leave ReadPassword waiting
// for Enter. So while the prompt is open, Ctrl-C turns echo back on and
// exits here instead, the way any other password prompt behaves.
func promptHidden(fd int, prompt string) (string, error) {
	state, err := term.GetState(fd)
	if err != nil {
		return "", fmt.Errorf("reading terminal state: %w", err)
	}
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM)
	done := make(chan struct{})
	defer func() {
		signal.Stop(sigs)
		close(done)
	}()
	go func() {
		select {
		case <-sigs:
			_ = term.Restore(fd, state)
			fmt.Fprintln(os.Stderr)
			os.Exit(130)
		case <-done:
		}
	}()

	fmt.Fprint(os.Stderr, prompt)
	b, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", fmt.Errorf("reading password: %w", err)
	}
	return string(b), nil
}

// readLine reads one line from r and drops the line ending. A last line
// without a newline counts.
func readLine(r io.Reader) (string, error) {
	line, err := bufio.NewReader(r).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("reading password from stdin: %w", err)
	}
	if line == "" && errors.Is(err, io.EOF) {
		return "", errors.New("no password on stdin")
	}
	return strings.TrimRight(line, "\r\n"), nil
}
