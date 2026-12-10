package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"megafactory/internal/build"
	"megafactory/internal/javalang"
	"megafactory/internal/jdk"
	"megafactory/internal/runcfg"
	"megafactory/internal/runner"
	"megafactory/internal/setup"
)

// runEditState is the Edit Configurations dialog. A draft is edited in
// isolation, so Cancel leaves the stored config alone.
type runEditState struct {
	open    bool
	sel     string
	draft   runcfg.Config
	editing bool
	adding  bool
	err     string
	// unwritten says the last save did not reach the file, so Save stays
	// enabled to try again though the store has the draft.
	unwritten bool
	// stashed keeps the unsaved draft of a config the user switched away
	// from, so moving between configs does not cost them their edits.
	stashed map[string]runcfg.Config
	// envRows are the Environment table's rows, and envSrc the draft text
	// they were last made from or written to.
	envRows []runcfg.EnvVar
	envSrc  string
	// envText is the form's one-line input; envTextSrc the draft text it
	// was last made from. envOpen is the table modal.
	envText    string
	envTextSrc string
	envOpen    bool
}

// stash parks the draft under its config, unless it is a new one: that has
// no id yet and is dropped when the user leaves it.
func (e *runEditState) stash() {
	if !e.editing || e.sel == "" {
		return
	}
	if e.stashed == nil {
		e.stashed = map[string]runcfg.Config{}
	}
	e.stashed[e.sel] = e.draft
}

// pickRunConfig shows a config's form: its stashed draft when it has one,
// else the stored config.
func (a *App) pickRunConfig(e *runEditState, id string) {
	e.stash()
	e.sel, e.adding, e.err = id, false, ""
	if d, ok := e.stashed[id]; ok {
		e.draft, e.editing = d, true
		return
	}
	cfg, ok := a.runStore.ByID(id)
	e.draft, e.editing = cfg, ok
}

func (a *App) runPath() string {
	return filepath.Join(a.project, ".idea", "megafactory_run.json")
}

func (a *App) loadRunConfigs() {
	s, err := runcfg.Load(a.runPath())
	if err != nil {
		a.host.ShowError("Couldn't read megafactory_run.json", err.Error())
	}
	a.runStore = s
	a.runConfig = s.Selected()
	a.mainClasses, a.mainClassesErr, a.mainClassesBusy = nil, nil, false
	a.mainClassesSeq++
}

// saveRunConfigs writes the file, and reports whether it did.
func (a *App) saveRunConfigs() bool {
	if a.runStore == nil {
		return false
	}
	if err := a.runStore.Save(a.runPath()); err != nil {
		a.host.ShowError("Couldn't save megafactory_run.json", err.Error())
		return false
	}
	return true
}

// selectRunConfig keeps the toolbar selection and the file's selected id
// in step. A dropdown pick is the only caller that changes just the choice.
func (a *App) selectRunConfig(id string) {
	if a.runConfig == id {
		return
	}
	a.runConfig = id
	a.runStore.Select(id)
	a.saveRunConfigs()
}

// errCompile is a build that left compile errors, which Problems lists.
var errCompile = errors.New("the project has compile errors, see Problems")

// appResolver supplies the facts runcfg.Resolve cannot derive. Its methods
// run off the UI thread, inside host.run's job.
type appResolver struct {
	app     *App
	project string
	srv     langServer
	build   build.Project
}

func (r appResolver) Java(want string) (string, error) {
	installed := jdk.System.Installed()
	if want != "" {
		if n, err := strconv.Atoi(strings.TrimPrefix(want, "JavaSE-")); err == nil {
			for _, j := range installed {
				if j.Major == n {
					return j.Java(), nil
				}
			}
			return "", fmt.Errorf("no JDK %d installed", n)
		}
		candidates := []string{want}
		if filepath.IsAbs(want) {
			candidates = append(candidates, filepath.Join(want, "bin", "java"))
		}
		for _, p := range candidates {
			if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
				return p, nil
			}
		}
		return "", fmt.Errorf("no JDK at %q", want)
	}
	j, _, err := r.app.host.JavaJDK(context.Background(), func(setup.Progress) {})
	if err != nil {
		return "", err
	}
	return j.Java(), nil
}

func (r appResolver) Classpath(mainClass string) (string, []string, []string, error) {
	if r.srv == nil {
		return "", nil, nil, errors.New("the Java language server is not ready")
	}
	classes, err := r.srv.ResolveMainClasses()
	if err != nil {
		return "", nil, nil, err
	}
	project := ""
	for _, c := range classes {
		if c.MainClass == mainClass {
			project = c.ProjectName
			break
		}
	}
	if project == "" && len(classes) > 0 {
		project = classes[0].ProjectName
	}
	// What runs is jdtls's output, which a file changed behind its back
	// (another tool, a checkout) has not reached: build it afresh, and run
	// nothing that does not compile.
	status, err := r.srv.BuildWorkspace(mainClass, project)
	if err != nil {
		return "", nil, nil, fmt.Errorf("the build failed: %w", err)
	}
	switch status {
	case javalang.BuildWithErrors:
		return "", nil, nil, errCompile
	case javalang.BuildFailed:
		return "", nil, nil, errors.New("the build failed")
	case javalang.BuildCancelled:
		return "", nil, nil, errors.New("the build was cancelled")
	}
	modules, classpath, err := r.srv.ResolveClasspath(mainClass, project)
	return project, modules, classpath, err
}

func (r appResolver) Wrapper(string) ([]string, error) { return r.build.Command() }

func (r appResolver) ProjectRoot() string { return r.project }

func (r appResolver) Build() runcfg.BuildSystem {
	switch r.build.Kind {
	case build.KindMaven:
		return runcfg.BuildMaven
	case build.KindGradle:
		return runcfg.BuildGradle
	default:
		return runcfg.BuildNone
	}
}

// runCurrent runs the configuration the toolbar dropdown selected.
func (a *App) runCurrent() {
	if a.runStore == nil {
		return
	}
	cfg, ok := a.runStore.ByID(a.runConfig)
	if !ok {
		a.host.ShowError("No run configuration", "Add one in Edit Configurations.")
		return
	}
	a.startRun(cfg)
}

func (a *App) startRun(cfg runcfg.Config) {
	a.saveModified(func() { a.runSaved(cfg) })
}

// runSaved is startRun once every tab is on disk, which a build reads.
func (a *App) runSaved(cfg runcfg.Config) {
	gen := a.bumpRunGen()
	a.runStarting = gen
	a.compileFailed = ""
	project, srv := a.project, a.java.srv
	bp, _ := build.Detect(project)
	r := appResolver{app: a, project: project, srv: srv, build: bp}
	a.host.Run(func() func() {
		cmd, err := runcfg.Resolve(cfg, r)
		return func() {
			if gen != a.runGen {
				return
			}
			a.runStarting = 0
			if a.project != project {
				return
			}
			if errors.Is(err, errCompile) {
				a.showCompileErrors("Couldn't run " + cfg.Name)
				return
			}
			if err != nil {
				a.host.ShowError("Couldn't run "+cfg.Name, err.Error())
				return
			}
			a.launch(cmd, cfg.Name, gen)
		}
	})
}

// runBusy reports a run that is starting, which its build and the lookup
// of its classpath take time to do. A Stop or a newer run moves runGen on,
// which ends it here though the work goes on unseen.
func (a *App) runBusy() bool { return a.runStarting != 0 && a.runStarting == a.runGen }

func (a *App) bumpRunGen() int {
	a.runGen++
	return a.runGen
}

func (a *App) launch(cmd runcfg.Command, name string, gen int) {
	a.stopProc()
	a.bottomTab = 0
	a.showBottom = true
	a.focus = focusBottom
	a.runConsole = newRunConsole(name, gen)
	proc, err := a.host.StartProc(
		runner.Spec{Argv: cmd.Argv, Dir: cmd.Dir, Env: cmd.Env},
		func(l runner.Line) {
			a.host.Update(func() {
				if gen != a.runGen || a.runConsole == nil {
					return
				}
				a.runConsole.add(l.Text, l.Stream == runner.Stderr)
			})
		},
		func(err error) {
			a.host.Update(func() {
				if gen != a.runGen || a.runConsole == nil {
					return
				}
				a.runProc = nil
				a.runConsole.done = true
				if err != nil {
					a.runConsole.exit = err.Error()
				} else {
					a.runConsole.exit = "exited with code 0"
				}
			})
		},
	)
	if err != nil {
		a.host.ShowError("Couldn't start "+name, err.Error())
		return
	}
	a.runProc = proc
}

// stopProc hangs up the live process without invalidating the generation.
// A new run calls it before installing its own lines.
func (a *App) stopProc() {
	if a.runProc != nil {
		a.runProc.Stop()
		a.runProc = nil
	}
}

// stopRun is the user's Stop button. Bumping runGen drops any trailing
// lines or exit the killed process still delivers.
func (a *App) stopRun() {
	a.stopProc()
	a.runGen++
	if a.debug.live() {
		a.debugStop()
	}
}

// Shutdown kills what the app started, the run's process and the debugged
// program as the window closes, and starts stopping the language server.
func (a *App) Shutdown() {
	a.stopJava()
	a.stopProc()
	a.debugKill()
}

// WaitForJavaShutdown keeps the parent process alive after the UI exits.
func (a *App) WaitForJavaShutdown() {
	if stopped := a.java.stopping; stopped != nil {
		<-stopped
	}
}

func (a *App) rerun() {
	if cfg, ok := a.runStore.ByID(a.runConfig); ok {
		a.startRun(cfg)
	}
}

// runMain creates a config for a class with main or @SpringBootApplication
// and runs it, as the gutter and the editor's context menu ask.
func (a *App) runMain(rel, fqcn string, spring bool) {
	if a.runStore == nil {
		return
	}
	kind := runcfg.Application
	if spring {
		kind = runcfg.SpringBoot
	}
	cfg, err := a.runStore.Upsert(runcfg.Config{Name: path.Base(fqcn), Kind: kind, MainClass: fqcn})
	if err != nil {
		a.host.ShowError("Couldn't make a run configuration", err.Error())
		return
	}
	a.selectRunConfig(cfg.ID)
	a.startRun(cfg)
}

func (a *App) editConfigurations() {
	a.runEdit = &runEditState{open: true}
	// The form opens on the selected config, or the first one.
	first := a.runConfig
	if _, ok := a.runStore.ByID(first); !ok {
		first = ""
		if all := a.runStore.All(); len(all) > 0 {
			first = all[0].ID
		}
	}
	a.pickRunConfig(a.runEdit, first)
	a.loadMainClasses()
}

// loadMainClasses asks the server for the classes the main class picker
// offers. The server may not be up yet, or fail while it imports, so
// refreshMainClasses asks again as its state changes.
func (a *App) loadMainClasses() {
	srv, gen := a.java.srv, a.java.gen
	if srv == nil {
		return
	}
	a.mainClassesSeq++
	seq := a.mainClassesSeq
	a.mainClassesBusy = true
	a.host.Run(func() func() {
		cs, err := srv.ResolveMainClasses()
		return func() {
			if a.mainClassesSeq != seq {
				return
			}
			a.mainClassesBusy = false
			if a.java.gen != gen {
				return
			}
			a.mainClassesErr = err
			if err == nil {
				a.mainClasses = cs
			}
		}
	})
}

// refreshMainClasses loads the main classes again while the dialog that
// shows them is open.
func (a *App) refreshMainClasses() {
	if a.runEdit != nil {
		a.loadMainClasses()
	}
}

func specFor(kind runcfg.Kind) runcfg.Spec {
	for _, s := range runcfg.Specs() {
		if s.Kind == kind {
			return s
		}
	}
	return runcfg.Specs()[0]
}
