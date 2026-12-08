package agent

import (
	"bufio"
	"bytes"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// TestDefinerRewriter: a definer becomes its database's owner only at the
// start of a statement: never in row data, never in a routine's body past
// its first line, and the database is the one the dump last USEd. Lines
// longer than the head pass through unchanged, however they are split.
func TestDefinerRewriter(t *testing.T) {
	long := "INSERT INTO `t` VALUES ('" + strings.Repeat("DEFINER=`a`@`b` ", 2000) + "');"
	dump := strings.Join([]string{
		"USE `shop`;",
		"/*!50001 CREATE ALGORITHM=UNDEFINED */",
		"/*!50013 DEFINER=`olduser`@`%` SQL SECURITY DEFINER */",
		"/*!50001 VIEW `names` AS select 1 */;",
		"INSERT INTO `items` VALUES (1,'DEFINER=`x`@`y` in a value');",
		long,
		"DELIMITER ;;",
		"/*!50003 CREATE*/ /*!50017 DEFINER=`olduser`@`%`*/ /*!50003 TRIGGER items_audit AFTER INSERT ON items FOR EACH ROW INSERT INTO audit VALUES (NEW.id) */;;",
		"CREATE DEFINER=`root`@`localhost` PROCEDURE `p`()",
		"BEGIN",
		"CREATE DEFINER=`keep`@`me` VIEW v AS SELECT 1;",
		"END ;;",
		"DELIMITER ;",
		"USE `blog`;",
		"DELIMITER ;;",
		"/*!50106 CREATE*/ /*!50117 DEFINER=`olduser`@`%`*/ /*!50106 EVENT `tidy` ON SCHEDULE EVERY 1 DAY DO DELETE FROM posts */ ;;",
		"DELIMITER ;",
		"CREATE DEFINER=`root`@`localhost` FUNCTION `f`() RETURNS int RETURN 1",
	}, "\n") + "\n"
	want := strings.NewReplacer(
		"/*!50013 DEFINER=`olduser`@`%`", "/*!50013 DEFINER=`shop_owner`@`%`",
		"/*!50017 DEFINER=`olduser`@`%`*/ /*!50003 TRIGGER", "/*!50017 DEFINER=`shop_owner`@`%`*/ /*!50003 TRIGGER",
		"CREATE DEFINER=`root`@`localhost` PROCEDURE", "CREATE DEFINER=`shop_owner`@`%` PROCEDURE",
		"/*!50117 DEFINER=`olduser`@`%`*/ /*!50106 EVENT", "/*!50117 DEFINER=`blog_owner`@`%`*/ /*!50106 EVENT",
		"CREATE DEFINER=`root`@`localhost` FUNCTION", "CREATE DEFINER=`blog_owner`@`%` FUNCTION",
	).Replace(dump)
	for _, size := range []int{1, 7, 100, 4096, len(dump)} {
		var out bytes.Buffer
		rw := newDefinerRewriter(&out)
		for i := 0; i < len(dump); i += size {
			if _, err := rw.Write([]byte(dump[i:min(i+size, len(dump))])); err != nil {
				t.Fatal(err)
			}
		}
		if err := rw.Close(); err != nil {
			t.Fatal(err)
		}
		if out.String() != want {
			t.Fatalf("written %d at a time:\n%s", size, diffLines(out.String(), want))
		}
	}
}

// TestDefinerRewriterDropsNoAutoCreateUser: a MySQL 5.7 dump sets
// NO_AUTO_CREATE_USER before each routine, which MySQL 8 refuses
// (#1442 item 1). It comes out of the sql_mode lines, commas kept
// right, and nowhere else: row data that names it is left alone.
func TestDefinerRewriterDropsNoAutoCreateUser(t *testing.T) {
	dump := strings.Join([]string{
		"USE `shop`;",
		"INSERT INTO `notes` VALUES (1,'SET sql_mode = NO_AUTO_CREATE_USER');",
		"/*!50003 SET sql_mode              = 'ONLY_FULL_GROUP_BY,STRICT_TRANS_TABLES,NO_AUTO_CREATE_USER,NO_ENGINE_SUBSTITUTION' */ ;",
		"/*!50003 SET sql_mode              = 'NO_AUTO_CREATE_USER,NO_ENGINE_SUBSTITUTION' */ ;",
		"/*!50003 SET sql_mode              = 'STRICT_TRANS_TABLES,NO_AUTO_CREATE_USER' */ ;",
		"/*!50003 SET sql_mode              = 'NO_AUTO_CREATE_USER' */ ;",
		"SET @@SESSION.sql_mode = 'NO_AUTO_CREATE_USER,STRICT_ALL_TABLES';",
		"DELIMITER ;;",
		"CREATE DEFINER=`root`@`localhost` PROCEDURE `p`()",
		"BEGIN",
		"SET sql_mode = 'NO_AUTO_CREATE_USER';",
		"END ;;",
		"/*!50003 SET sql_mode              = 'NO_AUTO_CREATE_USER,ANSI_QUOTES' */ ;;",
		"DELIMITER ;",
	}, "\n") + "\n"
	want := strings.NewReplacer(
		"'ONLY_FULL_GROUP_BY,STRICT_TRANS_TABLES,NO_AUTO_CREATE_USER,NO_ENGINE_SUBSTITUTION'", "'ONLY_FULL_GROUP_BY,STRICT_TRANS_TABLES,NO_ENGINE_SUBSTITUTION'",
		"'NO_AUTO_CREATE_USER,NO_ENGINE_SUBSTITUTION'", "'NO_ENGINE_SUBSTITUTION'",
		"'STRICT_TRANS_TABLES,NO_AUTO_CREATE_USER'", "'STRICT_TRANS_TABLES'",
		"= 'NO_AUTO_CREATE_USER' */", "= '' */",
		"'NO_AUTO_CREATE_USER,STRICT_ALL_TABLES'", "'STRICT_ALL_TABLES'",
		"'NO_AUTO_CREATE_USER,ANSI_QUOTES'", "'ANSI_QUOTES'",
		"CREATE DEFINER=`root`@`localhost`", "CREATE DEFINER=`shop_owner`@`%`",
	).Replace(dump)
	for _, size := range []int{1, 13, len(dump)} {
		var out bytes.Buffer
		rw := newDefinerRewriter(&out)
		for i := 0; i < len(dump); i += size {
			if _, err := rw.Write([]byte(dump[i:min(i+size, len(dump))])); err != nil {
				t.Fatal(err)
			}
		}
		if err := rw.Close(); err != nil {
			t.Fatal(err)
		}
		if out.String() != want {
			t.Fatalf("written %d at a time:\n%s", size, diffLines(out.String(), want))
		}
	}
}

func diffLines(got, want string) string {
	g, w := strings.Split(got, "\n"), strings.Split(want, "\n")
	for i := range max(len(g), len(w)) {
		var a, b string
		if i < len(g) {
			a = g[i]
		}
		if i < len(w) {
			b = w[i]
		}
		if a != b {
			return "got  " + a[:min(len(a), 200)] + "\nwant " + b[:min(len(b), 200)]
		}
	}
	return ""
}

// TestReadHeld reads what a source prints before its dump.
func TestReadHeld(t *testing.T) {
	in := "V\t11.4.5-MariaDB-ubu2404\nS\tshop\t49152\nO\tshop\t3\t1\t0\t1\t1\t0\nT\tshop/items\t3\n" + mysqlDumpMark + "\n-- the dump\n"
	h, marked, err := readHeld(bufioReader(in))
	if err != nil || !marked {
		t.Fatal(marked, err)
	}
	if h.version != "11.4.5-MariaDB-ubu2404" || len(h.sizes) != 1 || h.sizes[0].Bytes != 49152 || h.objects["shop"].Views != 1 || h.rows["shop/items"] != 3 {
		t.Fatalf("%+v", h)
	}
	if _, _, err := readHeld(bufioReader("X\tstrange\n")); err == nil {
		t.Fatal("a line it does not read was taken")
	}
	if _, marked, _ := readHeld(bufioReader("V\t8.4.3\n")); marked {
		t.Fatal("no mark, but marked")
	}
}

// TestLineAbove: data never moves down a line.
func TestLineAbove(t *testing.T) {
	for _, c := range []struct {
		version, line string
		above         bool
	}{
		{"10.6.21-MariaDB", "10.11", false},
		{"11.4.5-MariaDB", "11.4", false},
		{"11.8.1-MariaDB", "11.4", true},
		{"8.0.41", "8.4", false},
		{"8.4.3", "8.4", false},
		{"9.1.0", "8.4", true},
		{"5.7.44", "8.4", false},
		{"nonsense", "8.4", true},
	} {
		if got := lineAbove(c.version, c.line); got != c.above {
			t.Errorf("lineAbove(%q, %q) = %v", c.version, c.line, got)
		}
	}
	if sourceEngine("10.6.21-MariaDB-ubu2004") != proto.EngineMariaDB || sourceEngine("8.0.41") != proto.EngineMySQL {
		t.Fatal("engines")
	}
	if v := versionString("mariadbd  Ver 11.4.5-MariaDB-ubu2404 for debian-linux-gnu on x86_64"); v != "11.4.5" {
		t.Fatal(v)
	}
}

// TestCompareHeld names what differs.
func TestCompareHeld(t *testing.T) {
	h := mysqlHeld{objects: map[string]proto.DBObjects{"shop": {Database: "shop", Tables: 2, Triggers: 1}}, rows: map[string]int64{"shop/a": 3, "shop/b": 1}}
	same := &proto.BackupSaved{Objects: []proto.DBObjects{{Database: "shop", Tables: 2, Triggers: 1, NotTransactional: []string{"b"}}}}
	if msg := compareHeld(h, same, []proto.Count{{Name: "shop/a", N: 3}, {Name: "shop/b", N: 1}}); msg != "" {
		t.Fatal(msg)
	}
	other := &proto.BackupSaved{Objects: []proto.DBObjects{{Database: "shop", Tables: 2}}}
	msg := compareHeld(h, other, []proto.Count{{Name: "shop/a", N: 2}, {Name: "shop/b", N: 1}})
	if !strings.Contains(msg, "0 triggers") || !strings.Contains(msg, "shop/a has 2 rows, the old one 3") {
		t.Fatal(msg)
	}
}

// TestMySQLOwnerNames: <database>_owner within MySQL's 32 characters.
func TestMySQLOwnerNames(t *testing.T) {
	if n := proto.MySQLOwner("wordpress"); n != "wordpress_owner" {
		t.Fatal(n)
	}
	long := strings.Repeat("a", 64)
	n := proto.MySQLOwner(long)
	if len(n) != 32 || !strings.HasSuffix(n, "_owner") || n == proto.MySQLOwner(strings.Repeat("a", 63)+"b") {
		t.Fatal(n)
	}
}

func bufioReader(s string) *bufio.Reader { return bufio.NewReader(strings.NewReader(s)) }
