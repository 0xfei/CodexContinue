// A fixed entry point for CodeTinue. No general-purpose interpreter or user paths.
#define PY_SSIZE_T_CLEAN
#include <Python.h>
#include <mach-o/dyld.h>
#include <limits.h>
#include <libgen.h>
#include <stdlib.h>
#include <string.h>

#include <fcntl.h>
#include <sys/clonefile.h>

// Narrow APFS primitives for the bundled reader. F_GETLK only probes locks.
static PyObject *index_unlocked(PyObject *self, PyObject *args) {
    int fd;
    if (!PyArg_ParseTuple(args, "i", &fd)) return NULL;
    struct flock probe = { .l_type = F_WRLCK, .l_whence = SEEK_SET };
    if (fcntl(fd, F_GETLK, &probe) < 0) return PyErr_SetFromErrno(PyExc_OSError);
    return PyBool_FromLong(probe.l_type == F_UNLCK);
}

static PyObject *index_clone(PyObject *self, PyObject *args) {
    int fd;
    const char *path;
    if (!PyArg_ParseTuple(args, "iy", &fd, &path)) return NULL;
    if (fclonefileat(fd, AT_FDCWD, path, 0) < 0) return PyErr_SetFromErrno(PyExc_OSError);
    Py_RETURN_NONE;
}

static PyMethodDef index_methods[] = {
    {"unlocked", index_unlocked, METH_VARARGS, NULL},
    {"clone", index_clone, METH_VARARGS, NULL},
    {NULL, NULL, 0, NULL}
};
static struct PyModuleDef index_module = {
    PyModuleDef_HEAD_INIT, "_ctindex", NULL, -1, index_methods
};
static PyObject *init_index(void) { return PyModule_Create(&index_module); }

static int add_path(PyConfig *cfg, const char *path) {
    wchar_t *decoded = Py_DecodeLocale(path, NULL);
    if (!decoded) return -1;
    PyStatus status = PyWideStringList_Append(&cfg->module_search_paths, decoded);
    PyMem_RawFree(decoded);
    return PyStatus_Exception(status) ? -1 : 0;
}

int main(int argc, char **argv) {
    int check = argc == 2 && !strcmp(argv[1], "--check");
    if (argc != 1 && !check) return 64;
    char raw[PATH_MAX], binary[PATH_MAX], resources[PATH_MAX], lib[PATH_MAX];
    uint32_t size = sizeof(raw);
    if (_NSGetExecutablePath(raw, &size) || !realpath(raw, binary)) return 65;
    if (snprintf(raw, sizeof(raw), "%s/../Resources", dirname(binary)) >= (int)sizeof(raw)
        || !realpath(raw, resources)
        || snprintf(lib, sizeof(lib), "%s/runtime.zip", resources) >= (int)sizeof(lib)) return 65;

    if (PyImport_AppendInittab("_ctindex", init_index) < 0) return 66;
    PyPreConfig pre;
    PyPreConfig_InitIsolatedConfig(&pre);
    pre.utf8_mode = 1;
    if (PyStatus_Exception(Py_PreInitialize(&pre))) return 66;
    PyConfig cfg;
    PyConfig_InitIsolatedConfig(&cfg);
    cfg.site_import = 0;
    cfg.write_bytecode = 0;
    cfg.module_search_paths_set = 1;
    cfg.install_signal_handlers = 0;
    if (PyStatus_Exception(PyConfig_SetBytesString(&cfg, &cfg.home, resources))
        || add_path(&cfg, lib) || add_path(&cfg, resources)) return 66;
    PyStatus status = Py_InitializeFromConfig(&cfg);
    PyConfig_Clear(&cfg);
    if (PyStatus_Exception(status)) return 67;
    int result = PyRun_SimpleString(check ?
        "import sys\n"
        "assert sys.flags.isolated and sys.flags.no_site and len(sys.path)==2\n"
        "import service, _ctindex, sqlite3, concurrent.futures, subprocess, pathlib, secrets\n"
        "assert sqlite3.connect(':memory:').execute('select 42').fetchone()==(42,)\n"
        "with concurrent.futures.ThreadPoolExecutor(1) as pool: assert pool.submit(secrets.token_hex, 8).result()\n"
        "print('PASS embedded runtime',sys.version.split()[0])\n"
        : "import service; service.main()\n");
    int failed = Py_FinalizeEx();
    return result || failed ? 68 : 0;
}
