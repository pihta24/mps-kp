import os
import subprocess
import tempfile
import unittest
from unittest import mock

import issue_bot


class OrphanIssueRecoveryTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.old_root = issue_bot.ROOT
        issue_bot.ROOT = self.temp.name
        self.addCleanup(setattr, issue_bot, "ROOT", self.old_root)

        self.students = os.path.join(self.temp.name, "students", "a12_kruglov_is")
        os.makedirs(os.path.join(self.students, "code"))
        with open(os.path.join(self.students, "variant.yaml"), "w", encoding="utf-8") as file:
            file.write("group: А-12\nm: 12\nname: Круглов И.С.\nchecker: Михалин С.Н.\n")
        with open(os.path.join(self.students, "issue"), "w", encoding="utf-8") as file:
            file.write("26\n")
        with open(os.path.join(self.students, "code", "prog1.a51"), "w", encoding="utf-8") as file:
            file.write("; сохранённая программа\n")

        self.output = os.path.join(self.temp.name, "github-output")
        self.runner_temp = os.path.join(self.temp.name, "runner-temp")
        os.makedirs(self.runner_temp)
        self.env = mock.patch.dict(os.environ, {
            "EVENT": "opened",
            "ISSUE_NUMBER": "101",
            "ISSUE_AUTHOR": "repo-owner",
            "REPO_OWNER": "repo-owner",
            "ISSUE_BODY_FILE": os.path.join(self.temp.name, "issue.md"),
            "COMMENT_FILE": os.path.join(self.temp.name, "comment.md"),
            "GITHUB_OUTPUT": self.output,
            "RUNNER_TEMP": self.runner_temp,
        })
        self.env.start()
        self.addCleanup(self.env.stop)
        with open(os.environ["ISSUE_BODY_FILE"], "w", encoding="utf-8") as file:
            file.write("### ФИО\nКруглов И.С.\n### Группа\nА-12\n### Вариант\n12\n")

    def response(self, status, body="", returncode=0):
        return subprocess.CompletedProcess(
            args=[],
            returncode=returncode,
            stdout=f"HTTP/2.0 {status} Test\ncontent-type: application/json\n\n{body}\n",
            stderr="",
        )

    def run_bot(self, response, author="repo-owner"):
        os.environ["ISSUE_AUTHOR"] = author
        with open(self.output, "w", encoding="utf-8"):
            pass
        with mock.patch.object(issue_bot, "nick_of", return_value="a12_kruglov_is"), \
                mock.patch.object(issue_bot.subprocess, "run", return_value=response):
            issue_bot.main()
        with open(self.output, encoding="utf-8") as file:
            output = file.read()
        reply_path = next(line.removeprefix("reply=") for line in output.splitlines() if line.startswith("reply="))
        with open(reply_path, encoding="utf-8") as file:
            return output, file.read()

    def test_owner_can_recover_exact_student_folder_after_404(self):
        output, reply = self.run_bot(self.response(404, '{"message":"Not Found"}', returncode=1))

        self.assertIn("Продолжаю папку `students/a12_kruglov_is/`", reply)
        self.assertIn("прежний Issue #26 отсутствует в этом репозитории", reply)
        self.assertNotIn("из закрытого Issue #26", reply)
        self.assertIn("dispatch=km1-next", output)
        with open(os.path.join(self.students, "issue"), encoding="utf-8") as file:
            self.assertEqual(file.read(), "101\n")
        with open(os.path.join(self.students, "code", "prog1.a51"), encoding="utf-8") as file:
            self.assertEqual(file.read(), "; сохранённая программа\n")

    def test_open_old_issue_is_not_taken_over(self):
        output, reply = self.run_bot(self.response(200, '"open"'))

        self.assertIn("Работайте там", reply)
        self.assertNotIn("dispatch=km1-next", output)
        with open(os.path.join(self.students, "issue"), encoding="utf-8") as file:
            self.assertEqual(file.read(), "26\n")

    def test_closed_old_issue_keeps_existing_takeover_behavior(self):
        output, reply = self.run_bot(self.response(200, '"closed"'), author="student")

        self.assertIn("Продолжаю папку `students/a12_kruglov_is/`", reply)
        self.assertIn("из закрытого Issue #26", reply)
        self.assertNotIn("отсутствует в этом репозитории", reply)
        self.assertIn("dispatch=km1-next", output)

    def test_non_owner_cannot_recover_missing_issue(self):
        output, reply = self.run_bot(self.response(404, '{"message":"Not Found"}', returncode=1), author="student")

        self.assertIn("только владелец репозитория", reply)
        self.assertNotIn("dispatch=km1-next", output)

    def test_student_identity_must_match_exactly(self):
        mismatches = (
            "group: А-17\nm: 12\nname: Круглов И.С.\n",
            "group: А-12\nm: 13\nname: Круглов И.С.\n",
            "group: А-12\nm: 12\nname: Другов И.С.\n",
        )
        for variant in mismatches:
            with self.subTest(variant=variant):
                with open(os.path.join(self.students, "variant.yaml"), "w", encoding="utf-8") as file:
                    file.write(variant)
                output, reply = self.run_bot(self.response(404, '{"message":"Not Found"}', returncode=1))

                self.assertNotIn("Продолжаю папку `students/a12_kruglov_is/`", reply)
                self.assertNotIn("dispatch=km1-next", output)
                with open(os.path.join(self.students, "issue"), encoding="utf-8") as file:
                    self.assertEqual(file.read(), "26\n")

    def test_non_404_api_failure_is_not_treated_as_missing(self):
        output, reply = self.run_bot(self.response(503, '{"message":"Service Unavailable"}', returncode=1))

        self.assertIn("Не удалось проверить статус прежнего Issue", reply)
        self.assertNotIn("dispatch=km1-next", output)
        with open(os.path.join(self.students, "issue"), encoding="utf-8") as file:
            self.assertEqual(file.read(), "26\n")


if __name__ == "__main__":
    unittest.main()
