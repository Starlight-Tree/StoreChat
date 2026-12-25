"""候補の差分の保存（evals/cycle/evaluate.py の diff_of。docs/adr/0056-improvement-cycle.md）。

残した周の差分だけから、作業コピーの変更を、きれいな写しに当て直せること（採用を決めた人が main に入れるときに使う）。
"""
import subprocess

import pytest

from cycle import evaluate


def git(folder, *args):
    subprocess.run(["git", "-C", str(folder), "-c", "user.name=test", "-c", "user.email=test@example.com", *args],
                   check=True, capture_output=True)


@pytest.fixture
def work(tmp_path):
    folder = tmp_path / "work"
    (folder / "forecaster").mkdir(parents=True)
    (folder / ".gitignore").write_text("__pycache__/\n")
    (folder / "forecaster" / "model.py").write_text("lags = 7\n")
    (folder / "forecaster" / "old.py").write_text("unused = True\n")
    git(folder, "init", "-q")
    git(folder, "add", ".gitignore", "forecaster/model.py", "forecaster/old.py")
    git(folder, "commit", "-q", "-m", "first")
    return folder


def test_差分から_新しいファイルも含めて_変更を当て直せる(tmp_path, work):
    # T-547
    changed = {
        "forecaster/model.py": b"lags = 14\n",
        "forecaster/staged.py": b"staged = True\n",
        "forecaster/holidays.py": b"untracked = True\r\n",  # 改行の形も変えない
        "forecaster/features/__init__.py": b"",
        "forecaster/features/table.bin": bytes(range(256)),
    }
    for name, content in changed.items():
        (work / name).parent.mkdir(parents=True, exist_ok=True)
        (work / name).write_bytes(content)
    git(work, "add", "forecaster/staged.py")
    (work / "forecaster" / "old.py").unlink()
    (work / "forecaster" / "__pycache__").mkdir()
    (work / "forecaster" / "__pycache__" / "model.pyc").write_bytes(b"cache")

    patch = tmp_path / "candidate.patch"
    patch.write_bytes(evaluate.diff_of(work))
    clean = tmp_path / "clean"
    subprocess.run(["git", "clone", "-q", str(work), str(clean)], check=True, capture_output=True)
    git(clean, "apply", str(patch))
    found = {str(path.relative_to(clean)): path.read_bytes() for path in (clean / "forecaster").rglob("*") if path.is_file()}
    assert found == changed


def test_差分を取れないときは_空の差分にせず_失敗にする(tmp_path):
    # T-547
    with pytest.raises(RuntimeError, match="差分"):
        evaluate.diff_of(tmp_path / "missing")
