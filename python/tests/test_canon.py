import hashlib
import unittest

from factbook.canon import encode, merkle_root


def h(b):
    return hashlib.sha256(b).digest()


class CanonTest(unittest.TestCase):
    def test_escapes(self):
        self.assertEqual(encode('"\\/'), '"\\u0022\\u005c/"')
        self.assertEqual(encode("\n\t\x7f\x1f"), '"\\u000a\\u0009\\u007f\\u001f"')
        self.assertEqual(encode("ÄéŸ"),'"\\u00c4\\u00e9\\u0178"')
        self.assertEqual(encode("\U0001F600"), '"\\ud83d\\ude00"')
        self.assertEqual(encode(" ~"), '" ~"')

    def test_key_order_by_utf8_bytes(self):
        # By UTF-16 code units U+FF5E < U+1F600; by UTF-8 bytes it is the other way round.
        d = {"b": 1, "a": 2, "Z": 3, "～": 4, "\U0001F600": 5}
        self.assertEqual(
            encode(d), '{"Z":3,"a":2,"b":1,"\\uff5e":4,"\\ud83d\\ude00":5}'
        )

    def test_no_white_space_and_numbers(self):
        self.assertEqual(encode({"a": [1, -1, 0], "b": {}}), '{"a":[1,-1,0],"b":{}}')

    def test_forbidden_values(self):
        for v in (True, None, -2, 1.5):
            with self.assertRaises(TypeError):
                encode(v)


class MerkleTest(unittest.TestCase):
    def test_empty_and_one(self):
        self.assertEqual(merkle_root([]), h(b""))
        self.assertEqual(merkle_root([b"x"]), h(b"\x00x"))

    def test_split_at_largest_power_of_two(self):
        L = [h(b"\x00" + bytes([i])) for i in range(7)]
        node = lambda a, b: h(b"\x01" + a + b)
        leaves = [bytes([i]) for i in range(7)]
        # n=7: k=4; right side n=3: k=2.
        expect = node(node(node(L[0], L[1]), node(L[2], L[3])), node(node(L[4], L[5]), L[6]))
        self.assertEqual(merkle_root(leaves), expect)
        # n=5: k=4 (not 2): ((0,1),(2,3)),4
        expect5 = node(node(node(L[0], L[1]), node(L[2], L[3])), L[4])
        self.assertEqual(merkle_root(leaves[:5]), expect5)
        # n=4: k=2 (strictly smaller than n)
        self.assertEqual(merkle_root(leaves[:4]), node(node(L[0], L[1]), node(L[2], L[3])))


if __name__ == "__main__":
    unittest.main()
